package server

// ══════════════════════════════════════════════════════════════════════
// **دعوة تطبيق رحّال غو بعد التسليم** (قرارُ المالك ٢٠٢٦-١٢-٠٢)
// ══════════════════════════════════════════════════════════════════════
//
// زبونُ طلب الواتساب اللي رقمُه ما عنده حساب بتطبيقنا: بعد ما يتسلّم طلبه بتوصله رسالةٌ عن التطبيق
// برابط غوغل بلاي — **مرّة وحدة لكلّ رقم** (`wa_app_invites`)، ومفتاحُها `whatsapp.app_invite_enabled`.
// **رابطٌ لا ملفّ** — إرسالُ ملفّاتٍ لأرقامٍ غريبة بيزيد خطر حظر رقم المنصّة.

import (
	"context"
	"strings"
	"time"

	"github.com/servacode/rahalgo/backend/internal/identity"
	"github.com/servacode/rahalgo/backend/internal/release"
)

// waAppInviteFallbackURL **رابطُ التطبيق على غوغل بلاي** إن لم يُكتب باللوحة — من معرّف الحزمة
// (`mobile/app-customer/build.gradle.kts`).
const waAppInviteFallbackURL = "https://play.google.com/store/apps/details?id=com.rahalgo.customer"

// waAppInviteText **نصُّ الدعوة** — والمبلغُ ثابتٌ بقرار المالك («بـ100 ليرة» لا «يبدأ من»).
const waAppInviteText = "شكراً لأنك طلبت من رحّال غو 🌷\n" +
	"صار عنا تطبيق رحّال غو، فيه جوائز وعروض ومسابقات، والتوصيل فيه بـ100 ليرة جديدة (10 آلاف ليرة قديمة).\n" +
	"نزّله من متجر غوغل بلاي باسم «رحّال غو»: "

// waAppInviteURL رابطُ اللوحة إن كان رابطَ غوغل بلاي، وإلّا رابطُ الحزمة.
func (s *Server) waAppInviteURL(ctx context.Context) string {
	raw := strings.TrimSpace(s.settings.GetString(ctx, release.PlayURLKey("customer")))
	if strings.HasPrefix(raw, "https://play.google.com/") {
		return raw
	}
	return waAppInviteFallbackURL
}

// waAppInviteClaim **يحجز الدعوةَ للرقم** — `false` إن ما بيستاهل (مفتاحٌ طافي، طلبٌ مو واتساب، رقمٌ
// عنده حساب، أو انبعتتله قبل).
func (s *Server) waAppInviteClaim(ctx context.Context, orderID string) (phone string, ok bool) {
	if !s.settings.GetBool(ctx, "whatsapp.app_invite_enabled") {
		return "", false
	}
	raw, isWA, err := s.orders.WhatsAppArrivedNotice(ctx, orderID)
	if err != nil || !isWA {
		return "", false
	}
	phone, valid := identity.NormalizePhone(raw)
	if !valid {
		return "", false
	}
	var registered bool
	if err := s.pg.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users
		WHERE (phone = $1 OR whatsapp_phone = $1) AND deleted_at IS NULL)`, phone).Scan(&registered); err != nil || registered {
		return "", false
	}
	tag, err := s.pg.Exec(ctx, `INSERT INTO wa_app_invites (phone, order_id) VALUES ($1, $2)
		ON CONFLICT (phone) DO NOTHING`, phone, orderID)
	if err != nil || tag.RowsAffected() == 0 {
		return "", false
	}
	return phone, true
}

// sendWAAppInvite **يبعت الدعوة بعد التسليم** — بالخلفية، فلا يؤخّر ردَّ الكابتن.
func (s *Server) sendWAAppInvite(ctx context.Context, orderID string) {
	phone, ok := s.waAppInviteClaim(ctx, orderID)
	if !ok {
		return
	}
	text := waAppInviteText + s.waAppInviteURL(ctx)
	go func() {
		sendCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if !s.sendText(sendCtx, phone, text) {
			s.logger.Warn("دعوة التطبيق: الرسالة لم تصل", "order", orderID)
		}
	}()
}
