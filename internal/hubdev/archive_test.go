package hubdev

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Ryo-del/Syne-protocol/hub"
)

func arcRecords(t *testing.T, authority *hub.Authority, enabled bool) ([]hub.ArchiveRecord, *hub.ArchiveKey) {
	t.Helper()
	k, _ := hub.GenerateArchiveKey()
	now := time.Now().Unix()
	g := authority.NewArchiveRecord(nil, hub.ArchiveRecord{Kind: hub.ArchGenesis, Org: "org1", Authority: authority.Pub}, now)
	ad := authority.NewArchiveRecord(&g, hub.ArchiveRecord{Kind: hub.ArchAdd, KeyID: k.KeyID(), AgreePub: k.AgreePub}, now)
	po := authority.NewArchiveRecord(&ad, hub.ArchiveRecord{Kind: hub.ArchPolicy, Enabled: enabled, Scope: hub.ScopeAll}, now)
	return []hub.ArchiveRecord{g, ad, po}, k
}

func TestDesktopArchiveRecipientStatusAndExport(t *testing.T) {
	ctx := context.Background()
	e, fc, alice, bob := readyEngine(t)

	// Архива нет: сообщение уходит без архивного получателя, пометки нет.
	if _, err := e.Send(ctx, "без архива", bob.login); err != nil {
		t.Fatal(err)
	}
	if fc.inbox[0].Envelope.HasArchive() || e.ArchiveInfo(ctx).Enabled || e.ChatArchived(ctx, bob.login) {
		t.Fatal("архив показан без реестра")
	}

	auth, _ := hub.GenerateAuthority()
	recs, key := arcRecords(t, auth, true)
	fc.archive = recs
	clock := time.Now().Add(2 * time.Minute)
	e.now = func() time.Time { return clock }

	info := e.ArchiveInfo(ctx)
	if !info.Enabled || info.Scope != hub.ScopeAll || info.Since == 0 {
		t.Fatalf("статус: %+v", info)
	}
	if !e.ChatArchived(ctx, bob.login) || e.ChatArchived(ctx, "stranger@other") || !e.ChatArchived(ctx, "group:5") {
		t.Fatal("пометка архивации чатов")
	}
	if _, err := e.Send(ctx, "секрет колледжа", bob.login); err != nil {
		t.Fatal(err)
	}
	env := fc.inbox[len(fc.inbox)-1].Envelope
	if !env.HasArchive() {
		t.Fatal("нет архивного получателя")
	}
	// Читают: Боб, свои устройства и архив; в конверте открытого текста нет.
	cert := bobCert(t, alice, fc.inbox[len(fc.inbox)-1])
	if pt, err := hub.Open(env, bob.study, cert); err != nil || string(pt) != "секрет колледжа" {
		t.Fatalf("Боб: %q %v", pt, err)
	}
	if pt, err := hub.OpenArchive(env, key, cert); err != nil || string(pt) != "секрет колледжа" {
		t.Fatalf("архив: %q %v", pt, err)
	}
	if raw, _ := json.Marshal(env); strings.Contains(string(raw), "секрет") {
		t.Fatal("открытый текст в конверте")
	}

	// Экспорт: TXT и подписанный JSON.
	name, data, err := e.Export(ctx, bob.login, "txt")
	if err != nil || !strings.HasSuffix(name, ".txt") || !strings.Contains(string(data), "секрет колледжа") ||
		!strings.Contains(string(data), "архивируется организацией") {
		t.Fatalf("txt: %q %v\n%s", name, err, data)
	}
	_, raw, err := e.Export(ctx, bob.login, "json")
	if err != nil {
		t.Fatal(err)
	}
	var se hub.SignedExport
	if err := json.Unmarshal(raw, &se); err != nil || hub.VerifyExport(se) != nil || len(se.Doc.Messages) != 2 {
		t.Fatalf("json: %v %+v", err, se.Doc)
	}
	if _, _, err := e.Export(ctx, bob.login, "xml"); err == nil {
		t.Fatal("неизвестный формат принят")
	}
	if _, _, err := e.Export(ctx, "nobody@org1", "txt"); err == nil {
		t.Fatal("выгрузка пустого чата")
	}

	// Подмена распорядителя: сообщения не уходят, пока человек не подтвердит.
	other, _ := hub.GenerateAuthority()
	fc.archive, _ = arcRecords(t, other, true)
	clock = clock.Add(5 * time.Minute)
	if _, err := e.Send(ctx, "после подмены", bob.login); err == nil || !strings.Contains(err.Error(), "ключ архива") {
		t.Fatalf("подмена не замечена: %v", err)
	}
	if !e.ArchiveInfo(ctx).Changed {
		t.Fatal("статус не сообщает о смене")
	}
	e.AcceptArchive()
	clock = clock.Add(5 * time.Minute)
	if _, err := e.Send(ctx, "после подтверждения", bob.login); err != nil {
		t.Fatalf("после подтверждения: %v", err)
	}
}
