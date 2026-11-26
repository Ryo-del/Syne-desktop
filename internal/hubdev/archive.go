package hubdev

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Ryo-del/Syne-protocol/hub"
)

// Организационный архив и экспорт переписки (файл 16 «Модель защиты данных»).
//
// Если организация включила архивирование, к сообщению добавляется получатель «архив организации»
// (его публичный ключ — в подписанном реестре, который облако отдаёт аккаунту). Шифртекст уходит во
// входящие облака как обычно; облако кладёт копию в очередь для сервера колледжа. Пользователь
// видит пометку «чат архивируется» и может выгрузить свою переписку.

const archiveTTL = time.Minute

// ErrArchiveChanged — распорядитель архива сменился: сообщения не уходят, пока человек не подтвердит.
var ErrArchiveChanged = errors.New("ключ архива организации изменился: подтвердите его в настройках")

// ArchiveInfo — режим архива для интерфейса.
type ArchiveInfo struct {
	Enabled bool   `json:"enabled"`
	Scope   string `json:"scope,omitempty"`
	Org     string `json:"org,omitempty"`
	Since   int64  `json:"since,omitempty"`
	Changed bool   `json:"changed,omitempty"`
}

// archiveStateLocked — проверенное состояние реестра архива; (nil, nil) — архива нет.
func (e *Engine) archiveStateLocked(ctx context.Context) (*hub.ArchiveState, error) {
	if !e.archAt.IsZero() && e.now().Sub(e.archAt) < archiveTTL {
		return e.arch, e.archErr
	}
	recs, err := e.cloud.Archive(ctx)
	if err != nil {
		return e.arch, nil // облако недоступно: действует последнее известное состояние
	}
	e.archAt = e.now()
	if len(recs) == 0 {
		e.arch, e.archErr = nil, nil
		return nil, nil
	}
	st, err := hub.ReplayArchive(recs, e.data.ArchivePin)
	if err != nil {
		if e.data.ArchivePin != "" && strings.Contains(err.Error(), "изменился") {
			e.arch, e.archErr = nil, ErrArchiveChanged
		} else {
			e.arch, e.archErr = nil, err // битый реестр не должен молча отключать архив
		}
		return nil, e.archErr
	}
	if st.Org != org(e.data.Login) {
		e.arch, e.archErr = nil, nil
		return nil, nil
	}
	if e.data.ArchivePin == "" {
		e.data.ArchivePin = hub.AuthorityID(st.Authority)
		e.persist()
	}
	e.arch, e.archErr = st, nil
	return st, nil
}

// archiveRecipients — архивные получатели для чата; пусто, если архив выключен или чат вне организации.
func (e *Engine) archiveRecipients(ctx context.Context, group bool, members []string) ([]hub.Certificate, error) {
	st, err := e.archiveStateLocked(ctx)
	if err != nil || st == nil {
		return nil, err
	}
	same := true
	for _, m := range members {
		if org(m) != org(e.data.Login) {
			same = false
		}
	}
	if !st.Applies(group, same) {
		return nil, nil
	}
	return st.Active(), nil
}

// ArchiveInfo — режим архива организации для показа пользователю.
func (e *Engine) ArchiveInfo(ctx context.Context) ArchiveInfo {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, err := e.archiveStateLocked(ctx)
	if errors.Is(err, ErrArchiveChanged) {
		return ArchiveInfo{Changed: true}
	}
	if st == nil || !st.Enabled {
		return ArchiveInfo{}
	}
	return ArchiveInfo{Enabled: true, Scope: st.Scope, Org: e.data.SchoolName, Since: st.Since}
}

// ChatArchived — архивируется ли чат с peer (login@org или group:<id>).
func (e *Engine) ChatArchived(ctx context.Context, peer string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, err := e.archiveStateLocked(ctx)
	if err != nil || st == nil {
		return false
	}
	if strings.HasPrefix(peer, "group:") {
		return st.Applies(true, true)
	}
	return st.Applies(false, org(peer) == org(e.data.Login))
}

// AcceptArchive подтверждает нового распорядителя архива.
func (e *Engine) AcceptArchive() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.data.ArchivePin = ""
	e.arch, e.archErr, e.archAt = nil, nil, time.Time{}
	e.persist()
}

// Export выгружает переписку с peer, доступную этому устройству. format: txt | json (подписан ключом устройства).
func (e *Engine) Export(ctx context.Context, peer, format string) (name string, data []byte, err error) {
	if format != "txt" && format != "json" {
		return "", nil, FormatError("формат выгрузки: txt или json")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	var msgs []hub.ExportMessage
	title, group := peer, strings.HasPrefix(peer, "group:")
	parts := map[string]bool{e.data.Login: true}
	for _, m := range e.data.Messages {
		if m.Peer != peer {
			continue
		}
		parts[m.From] = true
		if m.GroupName != "" {
			title = m.GroupName
		}
		em := hub.ExportMessage{ID: m.ID, At: m.TS * 1000, From: m.From, Mine: m.Outgoing, Text: m.Text}
		if m.Att != nil {
			em.Attachment = &hub.ExportAttachment{Name: m.Att.Name, Mime: m.Att.Mime, Size: m.Att.Size, SHA256: m.Att.SHA256}
			em.Text = m.Att.Caption
		}
		msgs = append(msgs, em)
	}
	if len(msgs) == 0 {
		return "", nil, FormatError("в этом чате нет сообщений для выгрузки")
	}
	sort.SliceStable(msgs, func(i, j int) bool { return msgs[i].At < msgs[j].At })
	if !group {
		parts[peer] = true
		if n := e.data.People[peer]; n != "" {
			title = n
		}
	}
	list := make([]string, 0, len(parts))
	for p := range parts {
		list = append(list, p)
	}
	sort.Strings(list)
	archived := false
	if st, aerr := e.archiveStateLocked(ctx); aerr == nil && st != nil {
		archived = st.Applies(group, group || org(peer) == org(e.data.Login))
	}
	doc := hub.NewExport(e.data.Login, peer, title, group, list, archived, msgs, e.now())
	base := strings.NewReplacer("/", "_", "\\", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_", "\n", " ").
		Replace(title) + "-" + e.now().Format("2006-01-02")
	if format == "txt" {
		return base + ".txt", []byte(doc.RenderTXT()), nil
	}
	dev, derr := e.requireReady()
	if derr != nil {
		return "", nil, derr
	}
	if e.own == nil {
		return "", nil, ErrNotReady
	}
	cert, cerr := e.own.Active(dev.DeviceID(), e.now())
	if cerr != nil {
		return "", nil, cerr
	}
	signed, serr := hub.SignExport(doc, dev, *cert)
	if serr != nil {
		return "", nil, fmt.Errorf("не удалось подписать выгрузку: %w", serr)
	}
	raw, merr := json.MarshalIndent(signed, "", "  ")
	return base + ".json", raw, merr
}
