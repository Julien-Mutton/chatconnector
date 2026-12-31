package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

type whatsapp struct {
	client    *whatsmeow.Client
	store     *messageStore
	health    *health
	restart   func()
	lastError atomic.Value

	linkMu sync.Mutex
	qr     string // empty when no linking attempt is running

	uploads sync.Map // message id -> chan *events.MediaRetry, see uploadAgain
}

func newWhatsapp(ctx context.Context, dir string, s *messageStore, h *health, restart func()) (*whatsapp, error) {
	db, err := openDB(dir, "session.db")
	if err != nil {
		return nil, err
	}
	log := waLogger{"whatsapp"}
	container := sqlstore.NewWithDB(db, "sqlite", log)
	if err := container.Upgrade(ctx); err != nil {
		return nil, err
	}
	device, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, err
	}

	// WhatsApp rejects old web versions, so follow the current one instead of the compiled-in one.
	if version, err := whatsmeow.GetLatestVersion(ctx, httpClient); err != nil {
		slog.Warn("could not look up the current WhatsApp version", "err", err)
	} else {
		store.SetWAVersion(*version)
	}
	store.DeviceProps.Os = proto.String("ChatConnector")
	store.DeviceProps.RequireFullSync = proto.Bool(true)

	whatsmeow.KeepAliveMaxFailTime = time.Minute // a dead connection, e.g. after a change of network

	w := &whatsapp{client: whatsmeow.NewClient(device, log), store: s, health: h, restart: restart}
	w.lastError.Store("")
	w.client.SetMediaHTTPClient(&http.Client{Transport: limited{http.DefaultTransport}})
	w.client.InitialAutoReconnect = true
	// Together with the handler's return value: a message that could not be saved is not acknowledged, so WhatsApp delivers it again.
	w.client.SynchronousAck = true
	w.client.AddEventHandlerWithSuccessStatus(w.handle)
	if w.Paired() {
		if err := w.client.Connect(); err != nil {
			w.lastError.Store(err.Error())
			slog.Error("connect failed", "err", err)
		}
	}
	return w, nil
}

func (w *whatsapp) Paired() bool      { return w.client.Store.ID != nil }
func (w *whatsapp) Online() bool      { return w.client.IsLoggedIn() && w.client.IsConnected() }
func (w *whatsapp) LastError() string { return w.lastError.Load().(string) }

// QR returns the current linking code as QR text, starting a linking attempt if none is running.
// An attempt lasts under three minutes and changes its code every 20 to 60 seconds.
func (w *whatsapp) QR() (string, error) {
	w.linkMu.Lock()
	defer w.linkMu.Unlock()
	if w.Paired() {
		return "", errors.New("WhatsApp is already linked")
	}
	if w.qr != "" {
		return w.qr, nil
	}
	w.client.Disconnect()
	// Not a request context: the attempt has to outlive the page load that started it.
	codes, err := w.client.GetQRChannel(context.Background())
	if err != nil {
		return "", err
	}
	if err := w.client.Connect(); err != nil {
		return "", err
	}
	select {
	case first := <-codes:
		if first.Event != whatsmeow.QRChannelEventCode {
			return "", fmt.Errorf("WhatsApp answered %q: %v", first.Event, first.Error)
		}
		w.qr = first.Code
	case <-time.After(20 * time.Second):
		w.client.Disconnect()
		return "", errors.New("WhatsApp did not answer in time")
	}
	go w.followQR(codes)
	return w.qr, nil
}

func (w *whatsapp) followQR(codes <-chan whatsmeow.QRChannelItem) {
	for item := range codes {
		if item.Event == whatsmeow.QRChannelEventCode {
			w.setQR(item.Code)
			continue
		}
		slog.Info("linking", "result", item.Event, "err", item.Error)
		if item != whatsmeow.QRChannelSuccess && item != whatsmeow.QRChannelTimeout {
			w.lastError.Store(fmt.Sprintf("Linking failed: %s %v", item.Event, item.Error))
		}
	}
	// The library disconnects just after closing the channel; a new attempt before that would be cut off.
	time.Sleep(time.Second)
	w.setQR("")
}

func (w *whatsapp) setQR(code string) {
	w.linkMu.Lock()
	w.qr = code
	w.linkMu.Unlock()
}

// Pair returns a code the owner types into the phone instead of scanning the QR code.
func (w *whatsapp) Pair(ctx context.Context, phone string) (string, error) {
	if _, err := w.QR(); err != nil {
		return "", err
	}
	return w.client.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
}

func (w *whatsapp) Send(ctx context.Context, chat, text string) error {
	to, err := types.ParseJID(chat)
	if err != nil {
		return err
	}
	resp, err := w.client.SendMessage(ctx, to, &waE2E.Message{Conversation: proto.String(text)})
	if err != nil {
		return err
	}
	// Sent already, so a failure to save it must not be reported as a failed send.
	if err := w.store.addMessage(ctx, message{
		Chat: chat, ID: resp.ID, Sender: w.client.Store.ID.ToNonAD().String(), FromMe: true, ts: resp.Timestamp.Unix(), Text: text,
	}); err != nil {
		slog.Error("sent message not saved", "err", err)
	}
	return nil
}

// Account is the owner's own number, "" when not linked.
func (w *whatsapp) Account() string {
	if !w.Paired() {
		return ""
	}
	return w.client.Store.ID.ToNonAD().String()
}

// SendSelf writes to the owner's own chat. It is not saved here, so no AI app can read it.
func (w *whatsapp) SendSelf(ctx context.Context, text string) error {
	_, err := w.client.SendMessage(ctx, w.client.Store.ID.ToNonAD(), &waE2E.Message{Conversation: proto.String(text)})
	return err
}

// Unlink removes this app from the phone's list of linked devices. Saved messages stay.
func (w *whatsapp) Unlink(ctx context.Context) error {
	if !w.Paired() {
		return errors.New("WhatsApp is not linked")
	}
	if !w.Online() { // a broken connection cannot say goodbye, so only this side forgets the link
		w.client.Disconnect()
		return w.client.Store.Delete(ctx)
	}
	return w.client.Logout(ctx)
}

// Reconnect starts a fresh connection with the existing link.
func (w *whatsapp) Reconnect() error {
	if !w.Paired() {
		return errors.New("WhatsApp is not linked. Scan the QR code first.")
	}
	w.client.Disconnect()
	if err := w.client.Connect(); err != nil {
		return fmt.Errorf("WhatsApp cannot be reached: %w. Check the internet connection.", err)
	}
	if !w.client.WaitForConnection(15 * time.Second) {
		return errors.New("WhatsApp did not accept the connection yet. " + w.LastError() + " If it stays like this, link again.")
	}
	return nil
}

// Contacts maps chat ids to the name in the owner's address book, or else the name the contact chose.
func (w *whatsapp) Contacts(ctx context.Context) (map[string]string, error) {
	if !w.Paired() {
		return map[string]string{}, nil // the library has no contact store before linking
	}
	contacts, err := w.client.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(contacts))
	for jid, c := range contacts {
		for _, name := range []string{c.FullName, c.FirstName, c.BusinessName, c.PushName} {
			if name != "" {
				names[jid.String()] = name
				break
			}
		}
	}
	return names, nil
}

func (w *whatsapp) handle(evt any) bool {
	ctx := context.Background()
	var err error
	switch e := evt.(type) {
	case *events.Message:
		err = w.saveMessage(ctx, e)
	case *events.HistorySync:
		err = w.saveHistory(ctx, e)
	case *events.GroupInfo:
		if e.Name != nil {
			err = w.store.setGroupName(ctx, e.JID.String(), e.Name.Name)
		}
	case *events.JoinedGroup:
		err = w.store.setGroupName(ctx, e.JID.String(), e.Name)
	case *events.MediaRetry:
		if waiting, ok := w.uploads.LoadAndDelete(e.MessageID); ok {
			waiting.(chan *events.MediaRetry) <- e
		}
	case *events.Connected:
		w.lastError.Store("")
		go func() {
			w.health.clear("whatsapp")
			w.saveGroupNames(ctx)
		}()
	case *events.LoggedOut:
		w.health.notify("WhatsApp unlinked this server (" + e.Reason.String() + "). Open ChatConnector and scan the QR code to link it again")
		// The library deletes the dead session concurrently with this event; restarting before that is done would load it again.
		time.Sleep(5 * time.Second)
		w.restart()
	case events.PermanentDisconnect:
		w.lastError.Store("WhatsApp said: " + e.PermanentDisconnectDescription())
	}
	if err != nil {
		slog.Error("event not saved", "event", fmt.Sprintf("%T", evt), "err", err)
		w.health.set("save", "A WhatsApp event could not be saved: "+err.Error())
		return false
	}
	if _, ok := evt.(*events.Message); ok {
		w.health.clear("save")
	}
	return true
}

func (w *whatsapp) saveGroupNames(ctx context.Context) {
	groups, err := w.client.GetJoinedGroups(ctx)
	if err != nil {
		slog.Error("group names not loaded", "err", err)
		return
	}
	for _, g := range groups {
		if err := w.store.setGroupName(ctx, g.JID.String(), g.Name); err != nil {
			slog.Error("group name not saved", "err", err)
			return
		}
	}
}

func (w *whatsapp) saveHistory(ctx context.Context, e *events.HistorySync) error {
	for _, conv := range e.Data.GetConversations() {
		id := conv.GetID()
		if pn := conv.GetPnJID(); pn != "" {
			id = pn
		}
		chat, err := types.ParseJID(id)
		if err != nil {
			slog.Warn("history chat skipped", "err", err)
			continue
		}
		if chat.Server == types.GroupServer && conv.GetName() != "" {
			if err := w.store.setGroupName(ctx, chat.String(), conv.GetName()); err != nil {
				return err
			}
		}
		for _, m := range conv.GetMessages() {
			msg, err := w.client.ParseWebMessage(chat, m.GetMessage())
			if err != nil {
				slog.Warn("history message skipped", "err", err)
				continue
			}
			if err := w.saveMessage(ctx, msg); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *whatsapp) saveMessage(ctx context.Context, e *events.Message) error {
	switch e.Info.Chat.Server {
	case types.DefaultUserServer, types.HiddenUserServer, types.GroupServer:
	default:
		return nil // status updates, channels and bots
	}
	chat, err := w.canonical(ctx, e.Info.Chat)
	if err != nil {
		return err
	}
	sender, err := w.canonical(ctx, e.Info.Sender)
	if err != nil {
		return err
	}
	if p := e.Message.GetProtocolMessage(); p != nil {
		switch p.GetType() {
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			return w.store.editMessage(ctx, chat, p.GetKey().GetID(), sender, messageText(p.GetEditedMessage()))
		case waE2E.ProtocolMessage_REVOKE:
			if err := w.store.deleteFile(ctx, chat, p.GetKey().GetID(), sender); err != nil {
				return err
			}
			return w.store.editMessage(ctx, chat, p.GetKey().GetID(), sender, "[deleted]")
		}
		return nil
	}
	text := messageText(e.Message)
	if text == "" {
		return nil
	}
	if err := w.store.addMessage(ctx, message{
		Chat: chat, ID: e.Info.ID, Sender: sender, Name: e.Info.PushName,
		FromMe: e.Info.IsFromMe, ts: e.Info.Timestamp.Unix(), Text: text,
	}); err != nil {
		return err
	}
	return w.store.addFile(ctx, chat, e)
}

// canonical maps WhatsApp's hidden ids (LIDs) to phone numbers, so one person is one chat.
func (w *whatsapp) canonical(ctx context.Context, jid types.JID) (string, error) {
	jid = jid.ToNonAD()
	if jid.Server == types.HiddenUserServer {
		pn, err := w.client.Store.LIDs.GetPNForLID(ctx, jid)
		if err != nil {
			return "", err
		}
		if !pn.IsEmpty() {
			jid = pn.ToNonAD()
		}
	}
	return jid.String(), nil
}

func messageText(m *waE2E.Message) string {
	switch {
	case m.GetConversation() != "":
		return m.GetConversation()
	case m.GetExtendedTextMessage() != nil:
		return m.GetExtendedTextMessage().GetText()
	case m.GetImageMessage() != nil:
		return label("image", m.GetImageMessage().GetCaption())
	case m.GetVideoMessage() != nil:
		return label("video", m.GetVideoMessage().GetCaption())
	case m.GetDocumentMessage() != nil:
		return label("document", m.GetDocumentMessage().GetFileName()+" "+m.GetDocumentMessage().GetCaption())
	case m.GetAudioMessage() != nil:
		return "[audio]"
	case m.GetStickerMessage() != nil:
		return "[sticker]"
	case m.GetContactMessage() != nil:
		return label("contact", m.GetContactMessage().GetDisplayName())
	case m.GetLocationMessage() != nil:
		return label("location", m.GetLocationMessage().GetName())
	}
	return ""
}

func label(kind, detail string) string { return strings.TrimSpace("[" + kind + "] " + detail) }
