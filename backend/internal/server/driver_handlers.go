package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/servacode/rahalgo/backend/internal/cashbox"
	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/drivermonitor"
	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/media"
	"github.com/servacode/rahalgo/backend/internal/notifications"
	"github.com/servacode/rahalgo/backend/internal/orders"
	"github.com/servacode/rahalgo/backend/internal/shamcash"
	"github.com/servacode/rahalgo/backend/internal/shifts"
	"github.com/servacode/rahalgo/backend/internal/textguard"
)

// بوابة السائق.
//
// كان السائق **الطرف الوحيد بلا باب**: سبعة انتقالات من أصل أربعة عشر مخوّلة
// لدوره في خارطة الحالات، ولا نقطة واحدة في الخادم تناديها باسمه — فيحرّكها
// موظّف العمليات نيابةً عنه بالهاتف. النظام يقول إنه فاعل، والواقع أن غيره
// يكتب باسمه.
//
// وكل نقطة هنا تتحقق أن الطلب **طلبُه هو** — إلا الطابور، فهو معروضٌ للجميع
// بحكم كونه طابوراً.

var (
	errNotYourOrder  = httpx.NewError(http.StatusForbidden, "not_your_order", "errors.not_your_order")
	errOrderTaken    = httpx.NewError(http.StatusConflict, "order_taken", "errors.order_taken")
	errCashLimitFull = httpx.NewError(http.StatusConflict, "cash_limit_reached", "errors.cash_limit_reached")
	errBadFailReason = httpx.NewError(http.StatusBadRequest, "bad_fail_reason", "errors.bad_fail_reason")
	errNotOnShift    = httpx.NewError(http.StatusConflict, "not_on_shift", "errors.not_on_shift")
	errTooManyActive = httpx.NewError(http.StatusConflict, "too_many_active_orders", "errors.too_many_active_orders")
	// errWhatsAppRequired **لا دوامَ قبل توثيق الرقم** — بقرار المالك.
	errWhatsAppRequired = httpx.NewError(http.StatusConflict, "whatsapp_required", "errors.whatsapp_required")
)

// handleDriverMe حالته: دوامه، ونقدٌ بحوزته، وأجرٌ له، وحصيلة يومه.
func (s *Server) handleDriverMe(w http.ResponseWriter, r *http.Request) {
	uid := userIDFrom(r)
	var out struct {
		FullName       string     `json:"full_name"`
		OnShift        bool       `json:"on_shift"`
		ShiftStartedAt *time.Time `json:"shift_started_at"`
		// ShiftLockedUntil **ما بيقدر يسكّر قبلها** — نهايةُ فترة المنصّة، وفاضي = مو مقفول.
		ShiftLockedUntil *time.Time `json:"shift_locked_until,omitempty"`
		// ShiftCloseRequest **آخرُ طلب سكّر** من ١٢ ساعة.
		ShiftCloseRequest *shiftCloseReq `json:"shift_close_request,omitempty"`
		// ما عليه وما له — دفتران لا يلتقيان
		CashHeld  int64 `json:"cash_held"`
		CashLimit int64 `json:"cash_limit"`
		Balance   int64 `json:"balance"`
		// حصيلة اليوم بتوقيت دمشق لا UTC: يومُ السائق ينتهي عنده لا في غرينتش
		TodayDelivered int `json:"today_delivered"`
		// TodayFailed ما لم يُسلَّم اليوم — **ولا يُخفى.**
		//
		// كانت الشاشةُ تعرض المسلَّمَ وحدَه، **فيومٌ فيه ثلاثُ تسليماتٍ وتعذّرٌ
		// واحدٌ يُقرأ ثلاثَ تسليمات.** والسائقُ يعرف أنّه وقف عند بابٍ ولم
		// يُسلّم، **فشاشةٌ لا تذكره تُقرأ إخفاءً لا اختصاراً** — ثمّ يُسأل عنه
		// في آخر الشهر ولا يجد له أثراً في تطبيقه.
		TodayFailed int   `json:"today_failed"`
		TodayEarned int64 `json:"today_earned"`
		// TodayCompensated تعويضاتُ اليوم — **جزءٌ من `TodayEarned` لا زيادةٌ
		// عليه**، ويُعرض وحدَه ليُعرف أنّ فيه مالاً لم يأتِ من تسليم.
		TodayCompensated int64 `json:"today_compensated"`
		ActiveOrders     int   `json:"active_orders"`

		// ── قواعدُ تحكم شاشتَه — تُرسَل إليها ولا تُخمَّن ───────────────
		//
		// (جردُ لوحة السائق ٢٠٢٦-٠٨-٠٩ · قرارُ المالك: «نفّذها كلَّها».)

		// MaxActiveOrders **سقفُ ما بيده معاً.**
		//
		// **كان يعرفه بالرفض وحدَه**: يضغط «خذ» فيُردّ — ولا شيءَ قبل ذلك
		// يقول له إنّه بلغ حدَّه. **وحدٌّ لا يُرى يُقرأ عطباً في التطبيق.**
		MaxActiveOrders int64 `json:"max_active_orders"`

		// RequirePhoto **أتُطلب صورةُ التسليم؟**
		//
		// **كان المحرّكُ يحترم الإعدادَ والشاشةُ لا تقرؤه**: كلُّ ضغطةٍ على
		// «سُلّم» تفتح نافذةَ الصورة، مُطفأً كان أو مُشغَّلاً. **فيُطفئه
		// المالكُ ولا ينطفئ** — خطوةٌ ألغاها تبقى في يد السائق.
		RequirePhoto bool `json:"require_photo"`

		// LocationPingSec **كم بين نبضةِ موضعٍ وأخرى.**
		//
		// **كان ستّين ثانيةً مكتوبةً في الشيفرة** — ومقايضةُ البطّاريّة بدقّة
		// التوزيع قرارُ مالكٍ لا قرارُ مبرمج.
		LocationPingSec int64 `json:"location_ping_sec"`
		// LocationPingActiveSec **نبضتُه ما دام معه طلبٌ شغّال** (٢٠٢٦-١٠-١٩) — أسرعُ بكثير.
		LocationPingActiveSec int64 `json:"location_ping_active_sec"`
		// LocationPingOffSec **نبضتُه ودوامُه مسكّر** (٢٠٢٦-١١-٢٢) — التطبيقُ بيضل يبعت طالما مسجّل دخول.
		LocationPingOffSec int64 `json:"location_ping_off_sec"`

		// AvgSpeedKmh **منه يُحسب الوقتُ المتوقَّع من المسافة.**
		//
		// **والحسابُ في الشاشة لا في الخادم**: المسافةُ تتبدّل مع كلّ نبضةِ
		// موضع، **ونداءٌ لكلّ متر عبثٌ** — والسرعةُ ثابتةٌ تُقرأ مرّة.
		AvgSpeedKmh int64 `json:"avg_speed_kmh"`

		// ── تقييمُه — كما يراه زبائنُه ────────────────────────────────
		//
		// (قرارُ المالك ٢٠٢٦-٠٨-١٢: «بالأعلى جانب المحفظة لازم يكون
		//  موجود تقييم السائق».)
		//
		// **ورقمٌ يُعرض للسائق يجب أن يكون رقمَ الإدارة نفسَه** — وإلّا
		// جادل من رأى في تطبيقه غيرَ ما يقرأ عليه المكتب. **فمتوسّطُ
		// كلِّ نجومه** لا متوسّطُ شهرٍ ولا متوسّطُ صفحة.
		//
		// Rating صفرٌ يعني «لم يُقيَّم بعد» — RatingCount يفصل بينه وبين
		// صفرٍ حقيقيّ، **ولا صفرَ حقيقيّ أصلاً** (النجوم من واحدٍ إلى
		// خمسة)، **لكنّ من رأى «٠٫٠» بلا عددٍ ظنّها حكماً عليه.**
		Rating      float64 `json:"rating"`
		RatingCount int     `json:"rating_count"`

		// AvatarURL صورتُه — **وفارغةٌ تعني حرفَ اسمه في دائرة.**
		//
		// (قرارُ المالك ٢٠٢٦-٠٨-١٢: «قبل أيقونة المحفظة لازم نحطّ صورة
		//  البروفايل واسم المستخدم».)
		//
		// **والمصغَّرةُ لا الأصل**: دائرةٌ بعرض ثمانيةٍ وعشرين نقطة،
		// **وصورةُ هاتفٍ كاملةٌ لملئها** ميغابايتٌ يُحمَّل في كلّ إقلاع.
		AvatarURL *string `json:"avatar_url"`

		// Suspended **أحسابُه موقوف؟** (٢٠٢٦-١٠-٠٢) — يُكمل طلبَه القائمَ وحدَه،
		// **ويُقال له ذلك** بدل أن تُردّ عليه الأبوابُ واحداً واحداً بلا سبب.
		Suspended bool `json:"suspended"`

		// ── مسافةُ طلباته اليوم (قرارُ المالك ٢٠٢٦-١١-٠٥) ──────────────
		//
		// «شقد المسافة المقطوعة باليوم وتبدا بصفر اول الدوام وتبدا تزيد مع كل طلب.»
		// **يومُه يومُ الحساب** (من ساعة فتح الدوام) — كعدّ طلباته وأجره على البطاقة نفسها،
		// **ومن القيادة الفعليّة** كما يكتبها كانسُ المسافات بعد كلّ طلب (والطلبُ بيده «لحد هلق»).
		// **ولا يرى «بلا طلب»** — تلك مقارنةُ المكتب.
		TodayDriveM      int `json:"today_drive_m"`
		TodayDriveOrders int `json:"today_drive_orders"`

		// ── عدّادُ الدرّاجة (قرارُ المالك ٢٠٢٦-١١-٠٥) ─────────────────────
		//
		// OdometerMode **أتُطلب صورةُ العدّاد ورقمُه عند فتح الدوام وسكّره؟** — `off` · `ask`
		// (ويُسمح بالتخطّي) · `require`. **الإعدادُ كما هو**: التطبيقُ الذي يعرف الورقة يعمل به،
		// والقديمُ لا يقرؤه — **والفرضُ في المحرّك لمن أعلن `odometer_capable` وحدَه.**
		OdometerMode string `json:"odometer_mode"`
		// OdometerExempt **سمحت العمليّاتُ بفتح الدوام بلا صورةٍ مرّةً واحدة.**
		OdometerExempt bool `json:"odometer_exempt"`
		// OdometerLastKm **آخرُ رقمٍ سجّله** — يُعرض له تحت الحقل. وفارغٌ قبل أوّل قراءة.
		OdometerLastKm *float64 `json:"odometer_last_km"`

		// TermsVersion و TermsRequired **نسخةُ شروط العمل وأعليه أن يوافق** (قرارُ المالك
		// ٢٠٢٦-١١-٠٥) — **فيعرض التطبيقُ شريطَ الموافقة قبل أن يضغط «ابدأ الدوام».**
		TermsVersion  int64 `json:"terms_version"`
		TermsRequired bool  `json:"terms_required"`
	}
	err := s.pg.QueryRow(r.Context(), `
		SELECT u.full_name, u.on_shift, u.shift_started_at,
		       COALESCE((SELECT held FROM driver_cash_boxes WHERE driver_id = u.id), 0),
		       -- **وسقفُ النقد يُمرَّر من المخزن** — لا يُقرأ هنا برقمٍ مكتوب.
		       COALESCE(u.cash_limit_override, $2::bigint),
		       COALESCE((SELECT balance FROM wallets WHERE user_id = u.id), 0),
		       (SELECT count(*) FROM orders o WHERE o.driver_id = u.id AND o.status = 'delivered'
		          AND o.delivered_at >= account_day_start(account_day(now()))),
		       -- **وما تعذّر اليوم يُعدّ كما يُعدّ ما سُلّم** — وبوقت الإغلاق
		       -- لأنّ الفشلَ إغلاقٌ ولا وقتَ تسليمٍ له.
		       (SELECT count(*) FROM orders o WHERE o.driver_id = u.id AND o.status = 'failed'
		          AND o.closed_at >= account_day_start(account_day(now()))),
		       -- **وأجرُ اليوم يشمل التعويض.**
		       --
		       -- كان أجرَ التوصيل وحدَه، **فسائقٌ قاد مشواراً وتعذّر تسليمُه
		       -- يرى تعويضَه في رصيده ولا يراه في أجر يومه** — رقمان يختلفان
		       -- عن اليوم نفسِه، ولا سطرَ يفسّر الفرق. **وأجرٌ لا يُطابق ما دخل
		       -- المحفظةَ يُقرأ نقصاً في الحقّ.**
		       --
		       -- **وأجرُ التسليم يُحسب بيوم التسليم لا بيوم القيد** (٢٠٢٦-١٠-١٣):
		       -- تصحيحُ ثمن بضاعة #1002 قُيِّد بعد منتصف الليل، **فقرأ السائقُ
		       -- «كسبت −1,100» في يومٍ لم يعمل فيه بعد** — والتصحيحُ يخصّ يومَ
		       -- الطلب. والتعويضُ لا تسليمَ له فيبقى بوقت قيده.
		       COALESCE((SELECT sum(t.amount) FROM wallet_transactions t
		                 JOIN orders o ON o.id::text = t.ref
		                 WHERE t.user_id = u.id AND t.kind = 'driver_earning'
		                   AND o.delivered_at >= account_day_start(account_day(now()))), 0)
		       + COALESCE((SELECT sum(t.amount) FROM wallet_transactions t
		                 WHERE t.user_id = u.id AND t.kind = 'compensation'
		                   AND t.created_at >= account_day_start(account_day(now()))), 0),
		       COALESCE((SELECT sum(t.amount) FROM wallet_transactions t
		                 WHERE t.user_id = u.id AND t.kind = 'compensation'
		                   AND t.created_at >= account_day_start(account_day(now()))), 0),
		       (SELECT count(*) FROM orders o WHERE o.driver_id = u.id AND o.closed_at IS NULL),
		       -- **ومتوسّطُ نجومه على كلّ ما قُيّم** — لا على آخر عشرة.
		       --
		       -- **والطلبُ بلا نجومٍ لا يُعدّ صفراً**: أكثرُ الزبائن لا
		       -- يقيّمون، **ومن عدّ سكوتَهم صفراً** جعل سائقاً ممتازاً
		       -- يقرأ على نفسه «١٫٢».
		       COALESCE((SELECT avg(rt.driver_stars)::float8
		                 FROM order_ratings rt JOIN orders o ON o.id = rt.order_id
		                 WHERE o.driver_id = u.id AND rt.driver_stars IS NOT NULL), 0),
		       (SELECT count(*) FROM order_ratings rt JOIN orders o ON o.id = rt.order_id
		        WHERE o.driver_id = u.id AND rt.driver_stars IS NOT NULL),
		       am.thumb_path, u.status = 'suspended'
		FROM users u
		LEFT JOIN media am ON am.id = u.avatar_media_id
		WHERE u.id = $1`, uid, s.settings.GetInt(r.Context(), "drivers.cash_limit")).
		Scan(&out.FullName, &out.OnShift, &out.ShiftStartedAt, &out.CashHeld, &out.CashLimit,
			&out.Balance, &out.TodayDelivered, &out.TodayFailed, &out.TodayEarned,
			&out.TodayCompensated, &out.ActiveOrders, &out.Rating, &out.RatingCount,
			&out.AvatarURL, &out.Suspended)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **ومسافةُ طلباته اليوم** (`TodayDrive`). وتعذّرُها لا يُسقط شاشته: صفرٌ خيرٌ من شاشةٍ بيضاء.
	if m, n, err := s.TodayDrive(r.Context(), uid, time.Now()); err != nil {
		s.logger.Warn("مسافة اليوم: تعذّرت القراءة", "driver", uid, "error", err)
	} else {
		out.TodayDriveM, out.TodayDriveOrders = m, n
	}
	// **وعدّادُ الدرّاجة** — الوضع، وسماحُ العمليّات، وآخرُ رقم.
	out.OdometerMode = s.odometerMode(r.Context())
	if exID, _, _, err := s.pendingExemption(r.Context(), uid); err == nil {
		out.OdometerExempt = exID != ""
	}
	if last, err := lastOdometerKm(r.Context(), s.pg, uid); err == nil {
		out.OdometerLastKm = last
	}
	// **والقواعدُ تُقرأ من المخزن لا من الاستعلام** — ليست صفوفاً في `users`.
	out.MaxActiveOrders = s.settings.GetInt(r.Context(), "drivers.max_active_orders")
	out.RequirePhoto = s.settings.GetBool(r.Context(), "drivers.require_delivery_photo")
	out.LocationPingSec = s.settings.GetInt(r.Context(), "drivers.location_ping_sec")
	out.LocationPingActiveSec = s.settings.GetInt(r.Context(), "drivers.location_ping_active_sec")
	out.LocationPingOffSec = s.settings.GetInt(r.Context(), "drivers.location_ping_off_sec")
	// **وقفلُ السكّر وطلبُه** (قرارُ المالك ٢٠٢٦-١٢-٠١) — الشاشة بتعرف قبل ما يضغط.
	out.ShiftLockedUntil = s.shiftLockUntil(r.Context())
	if q, err := s.latestShiftCloseReq(r.Context(), uid); err == nil {
		out.ShiftCloseRequest = q
	}
	// **وسرعتُه هي سرعتُه** — لا رقمَ واحدٌ لكلّ السائقين. (قرارُ المالك
	// ٢٠٢٦-٠٨-١٢.) **وإعدادُ المالك يبقى أرضاً** لمن لا تاريخَ له بعد.
	out.AvgSpeedKmh = s.driverSpeedKmh(r.Context(), uid)
	if st, err := s.driverTermsStateOf(r, uid); err == nil {
		out.TermsVersion, out.TermsRequired = st.Version, st.Required()
	}
	// **والمسارُ يصير عنوانا** — كما في كلّ صورةٍ في المنصة.
	out.AvatarURL = media.SignedURLPtr(out.AvatarURL)
	httpx.JSON(w, http.StatusOK, out)
}

// handleDriverShift يرفع علَم الدوام أو ينزله.
func (s *Server) handleDriverShift(w http.ResponseWriter, r *http.Request) {
	// **وبدءُ الدوام** — وإغلاقُه لا يقطع طلباً جارياً بيد سائق.
	//
	// **وقبل قراءةِ الجسم** — فلا يُستهلك مفتاحُ تفرّدٍ لبابٍ مغلق.
	if !s.requireLaunch(w, r, launchDriverWork) {
		return
	}
	req, err := decode[struct {
		On bool `json:"on"`
		// Via **من أين سُكّر** — `logout` من الخروج من التطبيق (نسخةٌ جديدة)، وفارغٌ من المفتاح.
		Via string `json:"via"`
		// OdometerID **قراءةُ العدّاد** المرفوعة قبله (`POST /driver/odometer`) — تُربط بالدوام.
		OdometerID string `json:"odometer_id"`
		// OdometerCapable **التطبيقُ فيه ورقةُ العدّاد** — يرسله التطبيقُ الذي يعرفها وحدَه، ومنه
		// وحدَه يُطبَّق «إلزامي». **لا رقمُ النسخة**: تصليحٌ سريعٌ بلا الورقة قد يأخذ رقماً أكبر،
		// فلو حُكم بالرقم لَانقفل على السائق دوامُه ولا شاشةَ عنده للصورة.
		OdometerCapable bool `json:"odometer_capable"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// إنهاء الدوام وبيده طلبات جارية يترك زبائن معلّقين — يُنهي ما بدأه أولاً
	if !req.On {
		var active int
		if err := s.pg.QueryRow(r.Context(),
			`SELECT count(*) FROM orders WHERE driver_id = $1 AND closed_at IS NULL`,
			userIDFrom(r)).Scan(&active); err != nil {
			s.respondErr(w, err)
			return
		}
		if active > 0 {
			s.respondErr(w, httpx.NewError(http.StatusConflict, "has_active_orders", "errors.has_active_orders"))
			return
		}
		// **وما بيتسكّر قبل نهاية دوام المنصّة — ولا بتسجيل الخروج** (قرارُ المالك ٢٠٢٦-١٢-٠١،
		// `driver_shift_lock.go`): بيبعت طلب والإدارة بتقبل.
		if locked, why := s.driverShiftCloseBlocked(r.Context(), userIDFrom(r)); locked {
			s.respondErr(w, why)
			return
		}
	}
	// ══════════════════════════════════════════════════════════════════
	// **ولا يفتح دوامَه من لم يوثّق رقمَه**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٣: «لا يمكنه استقبال الطلبات بدون توثيق
	//  حسابه — اعتبره شرطاً للسائق».)
	//
	// **والبابُ هنا لا عند القبول**: من مُنع عند أوّل ضغطةٍ يكون قد فتح
	// تطبيقَه وانتظر الطلبات، **ثمّ يُردّ فلا يفهم لماذا** — وطلبٌ عُرض
	// عليه ورُدّ عنه يضيع وقتَ زبونٍ ينتظر.
	//
	// **والخروجُ من الدوام لا يُمنع**: من وُثّق ثمّ بدّل رقمَه يسقط
	// توثيقُه — **ولو مُنع الخروجُ لَبقي في دوامٍ لا يستطيع تركَه.**
	//
	// **والتحقّقُ في الخادم لا في الشاشة**: الشاشةُ تُخفي الزرّ، **ومن
	// ينادي النقطةَ مباشرةً لا يوقفه إخفاءُ زرّ.**
	// **وبعد الحادث لا دوامَ حتّى «السائقُ بخير»** — يؤكّدها موظّفُ عمليّاتٍ باسمه
	// (قرارُ المالك ٢٠٢٦-١٠-٠٤). **والخروجُ من الدوام لا يُمنع.**
	if req.On && s.driverAccidentLocked(r.Context(), userIDFrom(r)) {
		s.respondErr(w, errAccidentCheck)
		return
	}
	// **ولا دوامَ قبل الموافقة على شروط العمل الجديدة** (قرارُ المالك ٢٠٢٦-١١-٠٥) —
	// **لتطبيقٍ فيه شاشتُها وحدَه** (`driverTermsBlock`): القديمُ لا يُقفل.
	if req.On && s.driverTermsBlock(r, userIDFrom(r)) {
		s.respondErr(w, errDriverTermsRequired)
		return
	}
	if req.On && s.settings.RequireWhatsApp(r.Context(), "drivers.require_whatsapp") {
		var verified bool
		if err := s.pg.QueryRow(r.Context(),
			`SELECT whatsapp_verified_at IS NOT NULL FROM users WHERE id = $1`,
			userIDFrom(r)).Scan(&verified); err != nil {
			s.respondErr(w, err)
			return
		}
		if !verified {
			s.respondErr(w, errWhatsAppRequired)
			return
		}
	}

	// ══════════════════════════════════════════════════════════════════
	// **وعدّادُ الدرّاجة عند الفتح وعند السكّر** (قرارُ المالك ٢٠٢٦-١١-٠٥)
	// ══════════════════════════════════════════════════════════════════
	//
	// **في «إلزامي» لا يُفتح الدوامُ ولا يُسكَّر بلا قراءة** — «حصراً الصورة بالليل» — **للتطبيق
	// الذي أعلن أنّه يعرف الورقة وحدَه** (`odometer_capable`): القديمُ — وأيُّ نسخةٍ بلا الورقة —
	// يفتح ويسكّر كما كان حتّى يُفرض التحديث. وسماحُ العمليّات يفتح بلا صورةٍ مرّةً واحدة؛
	// **ولا سماحَ بالسكّر** (تسكّره العمليّات). **وقراءةٌ صالحةٌ تُربط بالدوام أيّاً كان الوضع.**
	ctx := r.Context()
	uid := userIDFrom(r)
	mode := "off"
	if req.OdometerCapable {
		mode = s.odometerMode(ctx)
	}
	phase := "end"
	if req.On {
		phase = "start"
	}
	reading, err := s.shiftReading(ctx, uid, req.OdometerID, phase)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **وما كان قبل الضغطة يُقرأ معها** — تذكيرُ المعالم لمن سكّر دوامَه فعلاً لا لمن ضغط مرّتين.
	// يرجعان من `shifts.Close` (الحالُ قبل السكّر).
	var wasOn bool
	var startedAt *time.Time
	// **وكل فتحٍ وسكّرٍ صفٌّ في سجلّ الدوام** (قرار المالك ٢٠٢٦-١١-٠٥) — `internal/shifts`.
	if req.On {
		var exID, exBy, exWhy string
		if reading == "" && mode == "require" {
			if exID, exBy, exWhy, err = s.pendingExemption(ctx, uid); err != nil {
				s.respondErr(w, err)
				return
			}
			if exID == "" {
				s.respondErr(w, errOdometerRequired)
				return
			}
		}
		shiftID, err := shifts.Open(ctx, s.pg, uid, appBuild(r), req.OdometerCapable)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		if reading != "" {
			if _, err := s.pg.Exec(ctx, `
				UPDATE driver_shifts SET start_reading_id = $2::uuid
				 WHERE id = $1::uuid AND start_reading_id IS NULL`, shiftID, reading); err != nil {
				s.respondErr(w, err)
				return
			}
		}
		if exID != "" {
			// **والسماحُ يُستهلك بهذا الفتح** — ويُكتب على الدوام من سمح وليش.
			if _, err := s.pg.Exec(ctx, `
				WITH used AS (
					UPDATE driver_odometer_exemptions SET used_at = now(), used_shift_id = $2::uuid
					 WHERE id = $1::uuid AND used_at IS NULL RETURNING id)
				UPDATE driver_shifts SET exempt_by = NULLIF($3, '')::uuid, exempt_reason = $4
				 WHERE id = $2::uuid AND EXISTS (SELECT 1 FROM used)`, exID, shiftID, exBy, exWhy); err != nil {
				s.respondErr(w, err)
				return
			}
		}
	} else {
		if reading == "" && mode == "require" {
			s.respondErr(w, errOdometerRequired)
			return
		}
		reason := shifts.ReasonDriver
		switch {
		case req.Via == "logout":
			reason = shifts.ReasonLogout
		case reading == "" && mode == "ask":
			reason = shifts.ReasonDriverSkipped
		}
		closed, err := shifts.Close(ctx, s.pg, uid, reason)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		wasOn, startedAt = closed.WasOn, closed.StartedAt
		if reading != "" && closed.ShiftID != "" {
			if _, err := s.pg.Exec(ctx, `
				UPDATE driver_shifts SET end_reading_id = $2::uuid
				 WHERE id = $1::uuid AND end_reading_id IS NULL`, closed.ShiftID, reading); err != nil {
				s.respondErr(w, err)
				return
			}
		}
	}
	s.touch("order", "ops") // العمليات ترى من يعمل الآن
	// **«لم تكتمل المعالم الـ٥ الخاصة بك بعد» عند الإغلاق** (قرارُ المالك ٢٠٢٦-١١-٠٥) — بيده
	// وحدَها: إغلاقُ الإدارة والطارئ والحادث وتركُ الطلب لا يُذكّر. `landmark_remind.go`.
	if !req.On && wasOn {
		s.remindLandmarksOnShiftEnd(r.Context(), userIDFrom(r), startedAt, time.Now())
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"on_shift": req.On})
}

type driverOrder struct {
	ID            string  `json:"id"`
	Number        int64   `json:"number"`
	Status        string  `json:"status"`
	MerchantName  string  `json:"merchant_name"`
	MerchantPhone *string `json:"merchant_phone"`
	AddressText   string  `json:"address_text"`
	Lat           float64 `json:"lat"`
	Lng           float64 `json:"lng"`
	CustomerName  string  `json:"customer_name"`
	// RecipientPhone **هاتفُ المستلِم في «لدي توصيلة» وحدَها** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — ليس على
	// التطبيق، **فاتّصالٌ وواتساب** بدل الحديث. **وفي الطلب العاديّ والخاصّ لا يُرسَل**: الزبونُ
	// يُوصَل إليه بالحديث، ورقمُه لا يصل السائق.
	RecipientPhone string `json:"recipient_phone,omitempty"`
	// HolderName/HolderPhone **صاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — كتبهما الزبون،
	// **فاتّصالٌ وواتساب** ليعرف أين الأمانة إن لم يشارك موقعَه. وفارغان لغير الأمانة.
	HolderName  string `json:"holder_name,omitempty"`
	HolderPhone string `json:"holder_phone,omitempty"`
	// Origin **أصلُ الطلب** — `app` أو `whatsapp` (قرارُ المالك ٢٠٢٦-١١-٠٥): التطبيقُ الجديدُ يكتب
	// «طلب واتساب» على البطاقة، **والقديمُ يتجاهل الحقل** (`ignoreUnknownKeys`) ويقرأ «لدي توصيلة».
	Origin string `json:"origin"`
	// WAAmanah **«أمانة من شخص» بالواتساب** (قرارُ المالك ٢٠٢٦-١١-١٢) — «استلم الأمانة من» قبل الاستلام
	// و«سلّمها لـ» بعده. **والقديمُ يتجاهله** (`ignoreUnknownKeys`).
	WAAmanah bool `json:"wa_amanah,omitempty"`
	// AmanahDirection **«أبعت» أم «أستقبل»** (قرارُ المالك ٢٠٢٦-١١-١٩) — في «أبعت» الكابتنُ يستلم من
	// الزبون ويقبض الأجرةَ منه، ويسلّم لـ`holder_*` (المستلِم). **والقديمُ يتجاهله** — ويقرأ «صاحب الأمانة».
	AmanahDirection string `json:"amanah_direction,omitempty"`
	// CustomerElsewhere **الزبونُ مو بعنوان التوصيل** (قرارُ المالك ٢٠٢٦-١١-٢٤) — جاوب «لا» على
	// «إنت هلق بعنوان التوصيل؟»: **عم يطلب لشخص تاني، فامشِ عالدبّوس لا على موقعه.**
	CustomerElsewhere bool `json:"customer_elsewhere,omitempty"`
	// PayShamcash **«الزبون رح يدفع شام كاش»** (قرار المالك ٢٠٢٦-١١-٢٥) — الكابتن بيلاقي «الزبون دفع
	// شام كاش» مختار سلفاً عند التسليم. **والقديم بيتجاهله** وبيسأل متل العادة.
	PayShamcash bool `json:"pay_shamcash,omitempty"`
	// **ولا رقمَ للزبون هنا — ولا في أيّ حمولةٍ تبلغ سائقاً.**
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «لازم الاثنان لا يقدران يوصلان لبعض إلّا
	//  عن طريق المنصّة فقط».)
	//
	// **وحُذف من الخادم لا من الشاشة**: رقمٌ يُرسَل ثمّ يُخفى في الواجهة
	// **موجودٌ لمن فتح أدوات المتصفّح** — والإخفاءُ في الشاشة ستارةٌ لا قفل.
	//
	// **والتواصلُ من `/orders/{id}/messages`** — قناةٌ مربوطةٌ بالطلب تنتهي
	// بانتهائه.
	Total   int64 `json:"total"`
	CashDue int64 `json:"cash_due"`
	// DeliveryFee **ما يكسبه هو** — لا ما يقبضه للمتجر.
	DeliveryFee int64 `json:"delivery_fee"`
	// FreeWaived **ما أُعفي منه الزبونُ من الأجرة** (توصيلٌ مجّانيّ بعرضٍ أو كود) — والسائقُ
	// يأخذ أجرتَه كاملةً (قرارُ المالك ٢٠٢٦-١٠-٢٦: «السائق ايضا يعرف ان التوصيلة مجانية
	// او مدفوعة»). و`delivery_fee` أعلاه الأجرةُ الكاملةُ لا ما دفعه الزبون.
	FreeWaived int64 `json:"free_waived"`
	// Subtotal و Discount **مجموعُ الأصناف وخصمُ الزبون** — لكتلة الفاتورة تحت الأصناف
	// (قرارُ المالك ٢٠٢٦-١٠-٣٠: «المجموع / التوصيل / الخصم / الإجمالي»).
	Subtotal int64 `json:"subtotal"`
	Discount int64 `json:"discount"`
	// TipDriver **إكراميةُ الزبون له** (قرارُ المالك ٢٠٢٦-١١-٢٥) — حصّتُه بعد نسبة المنصّة، صفرٌ = بلا.
	TipDriver int64 `json:"tip_driver"`
	// Items **ما يستلمه من المتجر باسمه وكميّته** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «بالبطاقة
	// لازم يكون واضح ع السائق شو هو الطلب… هيك السائق اصلا مايعرف شو الطلب»). كان
	// `items_count` وحدَه يصل — **فيقف عند المتجر لا يعرف أيَّ كيسٍ له.** **ومنذ ٢٠٢٦-١٠-٣٠
	// بأسعار البيع** — الفاتورةُ كاملةً كما يراها الزبون (قرارُ المالك).
	Items []driverItem `json:"items"`
	// PickupAddress **عنوانُ الاستلام كما كُتب** — لا اسمُ منطقةٍ:
	// **المنطقةُ وحدةُ تسعيرٍ قد تشمل المدينةَ كلَّها**، فيقرأ السائقُ
	// «مركز المدينة» في الطرفين ولا يعرف من أين ولا إلى أين.
	PickupAddress string     `json:"pickup_address"`
	ItemsCount    int        `json:"items_count"`
	ReadyAt       *time.Time `json:"ready_at"`
	PrepMinutes   *int       `json:"prep_minutes"`
	AcceptedAt    *time.Time `json:"accepted_at"`
	CreatedAt     time.Time  `json:"created_at"`
	// PickupLat نقطةُ الاستلام البديلة — تُملأ حين تكون البضاعةُ ليست في
	// المتجر: **طارئٌ وقع لسائقٍ سابقٍ وهي في يده حيث وقف.**
	//
	// **ومن ذهب إلى المطعم استلم طلباً ثانياً من مطبخٍ حضّر واحداً** — فتُدفع
	// البضاعةُ مرّتين، ويبقى الطلبُ الأوّل في الشارع.
	PickupLat  *float64 `json:"pickup_lat"`
	PickupLng  *float64 `json:"pickup_lng"`
	PickupNote string   `json:"pickup_note"`
	// AcceptsReturns هل يستردّ هذا المتجرُ بضاعةَ طلبٍ تعذّر تسليمُه.
	//
	// **سياسةُ متجرٍ لا قاعدةُ منصة** — وهي ما يقرّر إلى أين يمضي السائقُ
	// بالطعام: **إلى المطعم أو إلى المكتب.** ومن لم يعرف وقف في الشارع
	// يتّصل بمن يسأله.
	AcceptsReturns bool `json:"merchant_accepts_returns"`
	// FailReason رمزُ التعذّر — **ليُعرَض عليه سببُه فيما بقي في يده.**
	FailReason string `json:"fail_reason"`
	// ToPickupM كم بينه وبين نقطة الاستلام — **بالمتر، وسالبٌ يعني «لا يُعرف».**
	//
	// **ورقمٌ يقول «٤٠٠ متر» يُقرأ قراراً**: يبدأ بها لا بالتي بعدها. وبلاه
	// يفتح الخريطةَ لكلّ بطاقةٍ ليعرف أيُّها أقرب.
	//
	// **وسالبٌ لا صفر**: صفرٌ يعني «أنت هناك»، **والجهلُ ليس قرباً.**
	ToPickupM float64 `json:"to_pickup_m"`
	// LegM طولُ المشوار: من نقطة الاستلام إلى باب الزبون.
	LegM float64 `json:"leg_m"`
	// OfferExpiresAt متى ينقضي دورُه على هذا الطلب — **و`null` تعني بلا مهلة.**
	//
	// **في «الأسرع» لا مهلةَ أصلاً**: الطلبُ معروضٌ على الجميع حتّى يأخذه أحد.
	// **وفي «بالدور» هي كلُّ ما يملك** — وبلا عرضِها يفاجئه اختفاءُ البطاقة.
	OfferExpiresAt *time.Time `json:"offer_expires_at"`
	// NavLat نقطةُ الاستلام التي يمشي إليها — **البديلةُ إن وُجدت وإلّا المتجر.**
	//
	// **وتُفصَل عن `PickupLat`** التي تعني «البضاعةُ ليست في المتجر»: تلك
	// إشارةٌ وهذه وجهة، **وخلطُهما جعل زرَّ الملاحة يظهر في الحالة النادرة
	// ويغيب في الشائعة.**
	NavLat *float64 `json:"nav_lat"`
	NavLng *float64 `json:"nav_lng"`
	// EntranceLat/Lng **بابُ البناية** (قرارُ المالك ٢٠٢٦-١٠-٢١) — حفظه سائقٌ سابقٌ لعنوان
	// الزبون، **فالتوجيهُ إلى الباب لا إلى الدبّوس.**
	EntranceLat *float64 `json:"entrance_lat"`
	EntranceLng *float64 `json:"entrance_lng"`
	// Kind **نوعُ الطلب** — `custom` يشتريه السائقُ بنفسه ويستردّ عند التسليم.
	Kind string `json:"kind"`
	// CustomRequest ما طلبه الزبونُ بلفظه — **وهو كلُّ ما يعرفه السائقُ قبل
	// أن يتّفقا في المحادثة.**
	CustomRequest string `json:"custom_request"`
	// CustomPhotos **صورُ قائمة الزبون أو الغرض** (٢٠٢٦-١١-١١، هجرة ٠٥٤١) — روابطُ موقَّعة، و`[]` إن لا صور.
	CustomPhotos []string `json:"custom_photos"`
	// CustomGoodsAmount وCustomFee ما وُثّق — **و`nil` تعني «لم يُوثَّق بعد».**
	CustomGoodsAmount *int64 `json:"custom_goods_amount"`
	CustomFee         *int64 `json:"custom_fee"`
	// CustomGoodsUSD **ثمنُ البضاعة بالدولار بالسنتات** (قرارُ المالك ٢٠٢٦-١١-٠٩) — وnil: ليرة.
	CustomGoodsUSD *int64 `json:"custom_goods_usd"`
	// لقطةُ سياسة الأجرة وعرضُ السعر (Batch 2c) — ليعرف السائقُ أيحدّد
	// الأجرةَ أم تُفرَض عليه، وأأكّد الزبونُ العرضَ الحاليّ فيبدأ الشراء.
	CustomFeeSource          string `json:"custom_fee_source"`
	CustomFeeSnapshot        *int64 `json:"custom_fee_snapshot"`
	CustomDriverMayChangeFee bool   `json:"custom_driver_may_change_fee"`
	// **أمانةٌ أم مشتريات، وخطوةُ البضاعة** (٢٠٢٦-١٠-٠٣).
	CustomMode            string `json:"custom_mode"`
	CustomGoodsPending    bool   `json:"custom_goods_pending"`
	QuoteVersion          int64  `json:"quote_version"`
	QuoteConfirmedVersion *int64 `json:"quote_confirmed_version"`
	// QuoteRejectedAt **رفض الزبونُ السعر** (قرارُ المالك ٢٠٢٦-١٠-٢١) — فيرى السائقُ
	// «تعديل السعر» مكانَ الانتظار.
	QuoteRejectedAt *time.Time `json:"quote_rejected_at"`
	// ══════════════════════════════════════════════════════════════════
	// **«لدي توصيلة» كما يحتاجها من يحملها** (٢٠٢٦-١٠-٠٢)
	// ══════════════════════════════════════════════════════════════════
	//
	// **كانت الثلاثةُ في القاعدة ولا تُرسَل** — والتطبيقُ يفترض «النقطةُ
	// معروفة» حين يغيب الحقل: **فيُقاد السائقُ إلى نقطة المتجر نفسِه على
	// أنّها باب المستلِم، ويُعلَن وصولُه عند المتجر**، ولا يقرأ ما يحمل ولا
	// ممّن يقبض الأجرة.
	//
	// DropoffKnown **أنقطةُ التسليم معروفة؟** — وغيرُ المعروفة يُكتب مكانَها
	// موقعُ المتجر (`0170`)، **فلا يُمشى إليها ولا يُقاس عليها.**
	DropoffKnown bool `json:"dropoff_known"`
	// ParcelNote **ما يحمله** — كتبه المتجر.
	ParcelNote string `json:"parcel_note"`
	// DriverNote **ملاحظةُ المتجر للسائق في «لدي توصيلة»** (فحصُ جهاز المالك ٢٠٢٦-١٠-٠٣: «اتّصل قبل
	// الوصول» كتبها المتجرُ ولم تصل السائق). **وفارغةٌ لغيرها** — ملاحظاتُ الزبون شأنٌ آخر.
	DriverNote string `json:"driver_note"`
	// CustomerNote **«ملاحظات للسائق» اللي كتبها الزبون** بالعاديّ والخاصّ (قرارُ المالك ٢٠٢٦-١١-٢٠) —
	// كانت تُكتب ولا تصل الكابتن. **بلا رقم تواصل** كنصّ الطلب، وفارغةٌ في «لدي توصيلة» (هناك `DriverNote`).
	CustomerNote string `json:"customer_note"`
	// FeePayer **من يدفع الأجرة** — و`merchant_cash` يقبضها من المتجر عند الاستلام، و`recipient_wallet` دفعها
	// المستلِمُ (الطرفُ الآخر) من محفظته فلا يقبض شيئاً (قرارُ المالك ٢٠٢٦-١١-٢٨).
	FeePayer string `json:"fee_payer"`
	// DoorInstruction **أمرُ الإدارة عند باب الزبون** — `deliver_now` أو فارغ
	// (مساءَ ٢٠٢٦-١٠-٠٢). **يُقرأ هنا ولو ضاع الإشعار**: «الإدارة: سلّم الآن».
	// و`return_to_office` يظهر هنا مع مشوار الإرجاع وحدَه (`ReturnTo`) — **ويُقرأ
	// كذلك من `/driver/orders/{id}/outcome`.**
	DoorInstruction string `json:"door_instruction"`
	// DoorNote **كلمةُ الإدارة مع أمرها.**
	DoorNote string `json:"door_note"`
	// ReturnTo **مشوارُ إرجاع البضاعة** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — `office` أو `store`،
	// **وفارغٌ لكلّ طلبٍ سواه.** والطلبُ معه `failed`، **ووجهتُه في `lat`/`lng`
	// و`address_text`** (و`dropoff_known` كاذبٌ إن لم تُعرف النقطة) — فيُرسم طريقُه
	// كما يُرسم إلى الزبون، **والزرُّ الوحيدُ «سلّمت البضاعة»** (`goods-handed`).
	ReturnTo string `json:"return_to"`
	// ReturnLabel **اسمُ المتجر في الإرجاع إليه** — وفارغٌ للمكتب.
	ReturnLabel string `json:"return_label"`
	// DeliveryCodeRequired **أعلى الطلب كودُ تسليم؟** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — يطلبه
	// السائقُ من الزبون قبل «سُلّم». **والكودُ نفسُه لا يُرسَل للسائق أبداً.**
	DeliveryCodeRequired bool `json:"delivery_code_required"`
	// PayMerchant **ما يدفعه للمتاجر عند الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٥) — من سلفة
	// المكتب، **وصندوقُه يقبض من الزبون الباقي وحدَه.** وصفرٌ: لا شيءَ يُدفع.
	PayMerchant int64 `json:"pay_merchant"`
	// PayMerchants **لكلّ متجرٍ ما يدفعه له** — لطلبٍ من مصدرين.
	PayMerchants []orders.StorePay `json:"pay_merchants"`
	// TakeFromStores **«خد من المتجر X»** — فرقُ تعديلٍ بعد الاستلام يسترجعه من المتجر (النموذج ٢).
	TakeFromStores []orders.StorePay `json:"take_from_stores,omitempty"`
	// CommissionAsk **السؤالُ عن العمولة قبل «استلمت»** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — وغيابُه: لا سؤال.
	CommissionAsk *orders.CommissionAsk `json:"commission_ask,omitempty"`
	// Split **«صاروا طلبين»** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — للنسخة التي تعرف الزرّ وحدَها (`attachSplitStates`)،
	// **وغيابُه: لا زرّ.**
	Split *orders.SplitState `json:"split,omitempty"`
	// Handover **ما بيسلّمه عن الطلب: عمولةُ المتجر وحصّتُه من الأجرة ودورةُ قبضه** (قرارُ المالك ٢٠٢٦-١٢-٠٧)
	// — للنسخة التي تعرف قبضَ المستحقّات وحدَها (`attachHandovers`)، **وغيابُه: لا بطاقة.**
	Handover *orders.Handover `json:"handover,omitempty"`
	// CustomerLive **موقعُ الزبون المباشر إن شاركه وهو حديث** (قرارُ المالك ٢٠٢٦-١٠-١٦) —
	// يُلحَق في طلباته هو وحدَها (`attachDriverLive`)، **وغيابُه يعني: امشِ إلى الدبّوس.**
	CustomerLive *orders.LivePoint `json:"customer_live,omitempty"`
	// MapPrecision **الباب المتعلَّم وجودةُ الدبّوس وأقربُ معلمٍ ومسافةُ لوحة آخر الطريق** (٢٠٢٦-١٢-٠٢) — يُلحَق
	// في طلباته هو وحدَها (`attachDriverMapPrecision`)، وغيابُه: لا لوحةَ ولا تحذير.
	MapPrecision *orders.MapPrecision `json:"map_precision,omitempty"`
	// PartnerMerchantName **المتجرُ التابعُ الذي يشتري منه** في المشتريات (قرارُ المالك
	// ٢٠٢٦-١٠-١٥) — **وفراغٌ: يشتري من حيث شاء.** وما يدفعه له في `pay_merchant` بعد التوثيق.
	PartnerMerchantName string `json:"partner_merchant_name"`
	// DeliveryMode **«توصيل» أو «إحضار»** في «لدي توصيلة» (قرارُ المالك ٢٠٢٦-١٠-١٥) — `send` أو
	// `fetch`، وفارغٌ لغيرها. **وفي الإحضار تُقلب الوقفتان هنا** (`asFetchTrip`): الاستلامُ من
	// العنوان والتسليمُ للمتجر — فيمشي التطبيقُ طريقَه كما يمشي كلَّ طلب.
	DeliveryMode string `json:"delivery_mode"`
	// CollectAmount **مبلغٌ يدفعه للمتجر من جيبه ويقبضه من المستلِم** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
	// «ادفع للمتجر X من جيبك، واقبض من المستلم X». **خارجَ الدفتر والصندوق**، وnil: لا شيء.
	CollectAmount *int64 `json:"collect_amount"`
	// FetchAmount **ما كتبه أنّه دفعه بمكان الاستلام في «إحضار»** (قرارُ المالك ٢٠٢٦-١٠-١٦) —
	// ونسختُه وحالُ موافقة المتجر (`pending` · `approved` · `rejected`، وفارغٌ: لم يُكتب).
	// **ولا «استلمت» قبل الموافقة** إن طلب المتجرُ مبلغاً (`orders.FetchAmountBlocks`).
	FetchAmount        *int64 `json:"fetch_amount"`
	FetchAmountVersion int64  `json:"fetch_amount_version"`
	FetchAmountStatus  string `json:"fetch_amount_status"`
	// AmountCurrency **عملةُ المبلغين** — «SYP» أو «USD»، والدولارُ بالسنتات (٢٠٢٦-١٠-٢٠).
	AmountCurrency string `json:"amount_currency"`
	// Stops · NextStop **محطّاتُ الطلب بعدّة متاجر والتي يُذهب إليها الآن** (العقدُ §1، `driver_stops.go`)
	// — **وغائبتان في طلب المتجر الواحد.**
	Stops    []orders.DriverStop `json:"stops,omitempty"`
	NextStop *string             `json:"next_stop,omitempty"`
	// مقروءاتُ الوجهة — لا تُرسَل.
	storeLat, storeLng *float64
	storeAddr          string
}

const driverOrderSelect = `
	SELECT o.id, o.number, o.status,
	       -- **واسمُ المتجر فارغٌ في الطلب الخاصّ** — لا متجرَ له.
	       -- **وNULL في حقلٍ نصّيٍّ يُسقط مسحَ الصفّ كلِّه** لا هذا الحقل.
	       -- **وفي طلب الواتساب الاسمُ المنسوخ** (قرارُ المالك ٢٠٢٦-١١-٠٥) — فيقرؤه التطبيقُ
	       -- القديمُ حيث اعتاد، بلا تحديث.
	       COALESCE(m.name, o.pickup_name, ''),
	       -- ══════════════════════════════════════════════════════════════
	       -- **ورقمٌ واحدٌ لا رقمان**
	       -- ══════════════════════════════════════════════════════════════
	       --
	       -- (قرارُ المالك ٢٠٢٦-٠٨-١٢: «ما يصير رقم الهاتف مختلف عن
	       --  واتساب، هيك تخرب الدنيا».)
	       --
	       -- **وكان يُقرأ رقمُ واتساب ثمّ رقمُ الهاتف** — ورقمان لشخصٍ
	       -- واحدٍ يفترقان: **يبدّل أحدَهما وينسى الآخر**، فيصله رمزُ
	       -- الدخول على رقمٍ ولا يصله إشعارُ طلبه.
	       --
	       -- **والعمودُ باقٍ في القاعدة ولا يُقرأ** — وحذفُ عمودٍ فيه
	       -- بياناتٌ قرارُ مالكٍ لا تنظيفُ شيفرة.
	       -- **وفي طلب الواتساب رقمُ المتجر المكتوب** — زرُّ الاتّصال عند السائق (٢٠٢٦-١١-٠٥).
	       -- **ولا رقمَ لصاحب أمانة الواتساب** (قرارُ المالك ٢٠٢٦-١١-٣٠) — pickup_phone فيها رقمُ شخص.
	       CASE WHEN o.wa_amanah THEN NULL
	            ELSE COALESCE(NULLIF(mo.phone::text, ''), NULLIF(o.pickup_phone, '')) END,
	       -- **وأقربُ معلمٍ ملصقاً بالعنوان** (قرارُ المالك ٢٠٢٦-١٠-٢١، هجرة ٠٤٦٧) —
	       -- كما في orders.ViewFor للسائق: الحقلُ نفسُه فلا تحديثَ للتطبيق.
	       concat_ws(' · ', NULLIF(o.address_text, ''), NULLIF(o.near_landmark, '')),
	       ST_Y(o.dropoff::geometry), ST_X(o.dropoff::geometry),
	       COALESCE(cu.full_name, o.recipient_name, ''),
	       -- **ولا رقمَ لمستلِم طلب الواتساب أبداً** (قرارُ المالك ٢٠٢٦-١١-٠٥، البند ٧): «السائق
	       -- ما فيه ياخذ رقم أي زبون بشكل خارجي» — لا في الطابور ولا بعد القبول. **والتطبيقُ
	       -- يُخفي زرَّي الاتّصال والواتساب حين يصله فارغاً**، والسائقُ يتّصل بالمكتب.
	       CASE WHEN o.kind = 'merchant_delivery' AND o.origin <> 'whatsapp'
	            THEN COALESCE(o.recipient_phone, '') ELSE '' END,
	       o.total, o.cash_due,
	       COALESCE((SELECT sum(oi.qty) FROM order_items oi WHERE oi.order_id = o.id), 0),
	       o.ready_at, o.prep_minutes, o.accepted_at, o.created_at,
	       ST_Y(o.pickup_override::geometry), ST_X(o.pickup_override::geometry),
	       o.pickup_override_note, COALESCE(m.accepts_returns, false),
	       COALESCE(o.fail_reason, ''),
	       -- **من السائق إلى نقطة الاستلام** — ونقطةُ الاستلام قد تكون بديلةً
	       -- (بضاعةٌ مع سائقٍ وقع له طارئ)، فتُقاس إليها لا إلى المتجر.
	       --
	       -- **وموضعٌ شاخ لا يُقاس عليه**: من أغلق التطبيقَ قبل ساعةٍ يبقى
	       -- موضعُه مكتوباً، فيُحسب أقربَ الجميع وهو في بيته.
	       -- **وتُقاس من السائق السائل لا من صاحب الطلب**: في الطابور لا صاحبَ
	       -- له بعد، **والسؤالُ سؤالُ من ينظر الآن**: كم بيني وبين هذا الطلب؟
	       COALESCE(ST_Distance(
	           (SELECT du.last_location FROM users du
	            WHERE du.id = $1::uuid
	              AND du.last_location_at > now() - make_interval(mins => $2::int)),
	           ` + driverPickupPointSQL + `), -1),
	       -- **وطولُ المشوار** — من الاستلام إلى الباب.
	       -- **ونقطةٌ غيرُ معروفةٍ لا طولَ إليها** — المكتوبُ مكانَها موقعُ المتجر،
	       -- **فيُقرأ المشوارُ صفراً وهو مجهول.**
	       CASE WHEN o.dropoff_known
	            THEN COALESCE(ST_Distance(COALESCE(o.pickup_override, m.location), o.dropoff), -1)
	            ELSE -1 END,
	       -- **ومهلةُ دورِه — يراها ولا تنقضي عليه صامتة.**
	       --
	       -- (جردُ ٢٠٢٦-٠٨-٠٩.) **كان العمودُ مكتوباً في القاعدة ولا يُرسَل**:
	       -- للسائق خمسٌ وأربعون ثانيةً في «بالدور» ثمّ ينتقل الدور، **والبطاقةُ
	       -- تختفي من شاشته فجأةً بلا عدٍّ ولا إنذار.** فيظنّ عطباً في التطبيق،
	       -- **ولا يعرف أنّه كان يسابق وقتاً.**
	       o.offer_expires_at,
	       -- **ونقطةُ الاستلام الفعليّة — إليها يمشي.**
	       --
	       -- (جردُ ٢٠٢٦-٠٨-٠٩.) **كانت المسافةُ تُحسب في القاعدة وتُرسَل رقماً،
	       -- والنقطةُ تبقى هناك** — فيعرف السائقُ «٤٠٠ متر» ولا يستطيع أن يضغط
	       -- ليمشي إليها. **وزرُّ الملاحة كان للزبون وحدَه**، وللمتجر لا يظهر
	       -- إلّا في حالةٍ نادرة: بضاعةٌ مع سائقٍ وقع له طارئ.
	       --
	       -- **وهي البديلةُ إن وُجدت وإلّا فالمتجر** — نقطةٌ واحدةٌ يمشي إليها
	       -- مهما كان سببُها.
	       ST_Y((` + driverPickupPointSQL + `)::geometry),
	       ST_X((` + driverPickupPointSQL + `)::geometry),
	       -- **والطلبُ الخاصّ يُعرَف من نوعه** — لا متجرَ له ولا أصناف،
	       -- **وبطاقتُه تقول «اشترِ ثمّ سلّم» لا «استلم ثمّ سلّم».**
	       o.kind, COALESCE(o.custom_request, ''),
	       o.custom_goods_amount, o.custom_fee, o.custom_goods_usd,
	       -- **لقطةُ سياسة الأجرة وعرضُ السعر** (Batch 2c) — سلطةُ الأجرة وحالُ التأكيد.
	       o.custom_fee_source, o.custom_fee_snapshot, o.custom_driver_may_change_fee,
	       o.custom_mode, o.custom_goods_pending,
	       o.quote_version, o.quote_confirmed_version, o.quote_rejected_at,
	       -- ══════════════════════════════════════════════════════════
	       -- **ما تقوله البطاقةُ قبل أن يقرّر**
	       -- ══════════════════════════════════════════════════════════
	       --
	       -- (تصميمُ المالك للبطاقة ٢٠٢٦-٠٨-١٢.)
	       --
	       -- **وأجرةُ التوصيل غيرُ إجماليّ الطلب**: هي ما يكسبه هو،
	       -- **والإجماليُّ ما يقبضه للمتجر.** وكان يرى الثاني ويظنّه
	       -- الأوّل.
	       -- **والتوصيلُ المجانيّ لا يُصفّر أجرتَه** (٢٠٢٦-١٠-٢٦) — كان يرى «الأجرة 0» وهو يقبضها
	       -- كاملة. فالأجرةُ قبل الإعفاء، والإعفاءُ حقلٌ لحاله يقول «مجانيّةٌ للزبون».
	       o.delivery_fee + o.promo_delivery_waived, o.promo_delivery_waived,
	       -- ══════════════════════════════════════════════════════════
	       -- **وعنوانُ المتجر كما كتبه صاحبُه — لا اسمُ منطقته**
	       -- ══════════════════════════════════════════════════════════
	       --
	       -- (تصحيحُ المالك ٢٠٢٦-٠٨-١٢: «ليش حاطين عنواناً لصاحب المتجر
	       --  وللزبون مشان تكتبلي مركز المدينة؟».)
	       --
	       -- **والمنطقةُ وحدةُ تسعيرٍ لا عنوان**: مركزٌ ونصفُ قطرٍ تُحسب
	       -- به الأجرة، **وكلُّ المدينة قد تقع في واحدة.** فيقرأ السائقُ
	       -- «مركز المدينة» في الطرفين ولا يعرف من أين ولا إلى أين.
	       --
	       -- **والعنوانُ المكتوبُ هو ما يوصله**: «شارع الكهربا جانب مغسلة
	       -- أبو الهيف» — كتبه صاحبُه لأنّه يعرف بابَه.
	       --
	       -- **وموضعُ الاستلام البديلُ يسبق عنوانَ المتجر**: البضاعةُ
	       -- ليست فيه، **ومن قرأ عنوانَ المتجر ذهب إلى حيث لا شيء.**
	       CASE
	           -- **والكلمةُ تصل وإن لم يُلتقط موضع** (٢٠٢٦-١٠-٠٢): طارئٌ بلا موقعٍ
	           -- كان يكتبها ولا تظهر — **فيذهب التالي إلى مطعمٍ سلّم بضاعتَه.**
	           WHEN COALESCE(o.pickup_override_note, '') <> ''
	               THEN o.pickup_override_note
	           -- **وفي طلب الواتساب العنوانُ المكتوب** (٢٠٢٦-١١-٠٥).
	           ELSE COALESCE(NULLIF(m.address_text, ''), o.pickup_address, '')
	       END,
	       -- **وحقولُ «لدي توصيلة»** — فارغةٌ لغيرها، و«معروفة» صحيحٌ لغيرها.
	       -- **والأجرةُ دفعها الطرفُ الآخر من محفظته كلَّها** (orders/party_fee.go) ⇒ recipient_wallet:
	       -- لا يقبض شيئاً (والتطبيقُ القديمُ يقرؤه «تم الدفع من المحفظة — لا تقبض شيئاً»).
	       o.dropoff_known, COALESCE(o.parcel_note, ''),
	       CASE WHEN o.party_fee_paid_by IS NOT NULL AND o.wallet_paid > 0 AND o.cash_due = 0
	            THEN 'recipient_wallet' ELSE COALESCE(o.fee_payer, '') END,
	       COALESCE(o.notes, ''),
	       -- **وأمرُ الإدارة عند الباب** — مساءَ ٢٠٢٦-١٠-٠٢.
	       o.door_instruction, o.door_instruction_note,
	       -- **ومشوارُ الإرجاع القائم** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — وفارغٌ لما سواه.
	       CASE WHEN o.status = 'failed' AND o.goods_handed_at IS NULL
	            THEN COALESCE(o.return_to, '') ELSE '' END,
	       ST_Y(m.location::geometry), ST_X(m.location::geometry), COALESCE(m.address_text, ''),
	       -- **أعليه كودُ تسليم** — والكودُ نفسُه لا يُقرأ هنا.
	       o.delivery_code IS NOT NULL,
	       -- **والمتجرُ التابعُ في المشتريات** (٢٠٢٦-١٠-١٥) — اسمُه وحدَه.
	       COALESCE((SELECT pm.name FROM merchants pm WHERE pm.id = o.partner_merchant_id), ''),
	       -- **ووضعُ التوصيلة والمبلغُ الذي يُقبض من المستلِم** (قرارُ المالك ٢٠٢٦-١٠-١٥).
	       CASE WHEN o.kind = 'merchant_delivery' THEN o.delivery_mode ELSE '' END,
	       o.collect_amount,
	       -- **ومبلغُ الإحضار الحقيقيُّ وموافقةُ المتجر** (قرارُ المالك ٢٠٢٦-١٠-١٦).
	       o.fetch_amount, o.fetch_amount_version, COALESCE(o.fetch_amount_status, ''),
	       o.amount_currency,
	       -- **وبابُ البناية من عنوان الزبون** (٢٠٢٦-١٠-٢١).
	       -- **والمدخلُ المحفوظ ثمّ نقطةُ الوقوف المتعلَّمة** (هجرة ٠٥٧٦) بالحقلَين نفسيهما.
	       (SELECT ST_Y(d.point::geometry) FROM order_door(o.customer_id, o.recipient_phone, o.dropoff) d),
	       (SELECT ST_X(d.point::geometry) FROM order_door(o.customer_id, o.recipient_phone, o.dropoff) d),
	       -- **ومجموعُ الأصناف والخصم** — لكتلة الفاتورة (قرارُ المالك ٢٠٢٦-١٠-٣٠).
	       o.subtotal, o.discount,
	       -- **«إكرامية 10 ل.س»** (قرارُ المالك ٢٠٢٦-١١-٢٥) — حصّتُه: المقيّدةُ أو المتوقّعةُ باللقطة.
	       o.tip_amount - CASE WHEN o.tip_paid_at IS NOT NULL THEN o.tip_platform_cut
	                           ELSE o.tip_amount * o.tip_platform_percent / 100 END,
	       -- **وصاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — للأمانة وحدَها.
	       -- **وللسائق المُسنَد وحدَه** — لا لمن يرى الطلبَ في الطابور ($1 السائلُ نفسُه).
	       CASE WHEN o.kind = 'custom' AND o.custom_mode = 'amanah' AND o.driver_id = $1::uuid
	            THEN COALESCE(o.amanah_holder_name, '') ELSE '' END,
	       -- **ولا رقمَ لصاحب الأمانة أبداً** (قرارُ المالك ٢٠٢٦-١١-٣٠: «الرقم ما لازم يشوفه السائق ولا
	       -- يقدر ياخذه أصلاً») — الاسمُ وحدَه. والحقلُ باقٍ فارغاً كي لا ينكسر التطبيقُ القديم.
	       '',
	       -- **وأصلُ الطلب** — «طلب واتساب» على البطاقة (قرارُ المالك ٢٠٢٦-١١-٠٥).
	       o.origin, o.wa_amanah,
	       CASE WHEN o.kind = 'custom' AND o.custom_mode = 'amanah' THEN o.amanah_direction ELSE '' END,
	       o.customer_elsewhere, o.pay_shamcash
	FROM orders o
	LEFT JOIN merchants m ON m.id = o.merchant_id
	-- **والتوصيلةُ بلا زبون** — ضمٌّ صلبٌ يُخفيها عن السائق فلا يراها أبداً.
	LEFT JOIN users cu ON cu.id = o.customer_id
	LEFT JOIN users mo ON mo.id = m.owner_user_id`

func (s *Server) scanDriverOrders(w http.ResponseWriter, r *http.Request, sql string, args ...any) {
	out, err := s.loadDriverOrders(r, sql, args...)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

// loadDriverOrders **يقرأ طلباتِ السائق بأصنافها وما يدفعه** — ولا يكتب ردّاً،
// **فيُلحق بها من يناديه ما يخصّه** (`attachDriverLive` لطلباته هو وحدَها).
func (s *Server) loadDriverOrders(r *http.Request, sql string, args ...any) ([]driverOrder, error) {
	rows, err := s.pg.Query(r.Context(), sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []driverOrder{}
	for rows.Next() {
		var o driverOrder
		if err := rows.Scan(&o.ID, &o.Number, &o.Status, &o.MerchantName, &o.MerchantPhone,
			&o.AddressText, &o.Lat, &o.Lng, &o.CustomerName, &o.RecipientPhone,
			&o.Total, &o.CashDue, &o.ItemsCount, &o.ReadyAt, &o.PrepMinutes,
			&o.AcceptedAt, &o.CreatedAt,
			&o.PickupLat, &o.PickupLng, &o.PickupNote,
			&o.AcceptsReturns, &o.FailReason, &o.ToPickupM, &o.LegM,
			&o.OfferExpiresAt, &o.NavLat, &o.NavLng,
			&o.Kind, &o.CustomRequest, &o.CustomGoodsAmount, &o.CustomFee, &o.CustomGoodsUSD,
			&o.CustomFeeSource, &o.CustomFeeSnapshot, &o.CustomDriverMayChangeFee,
			&o.CustomMode, &o.CustomGoodsPending,
			&o.QuoteVersion, &o.QuoteConfirmedVersion, &o.QuoteRejectedAt,
			&o.DeliveryFee, &o.FreeWaived, &o.PickupAddress,
			&o.DropoffKnown, &o.ParcelNote, &o.FeePayer, &o.DriverNote,
			&o.DoorInstruction, &o.DoorNote,
			&o.ReturnTo, &o.storeLat, &o.storeLng, &o.storeAddr,
			&o.DeliveryCodeRequired, &o.PartnerMerchantName,
			&o.DeliveryMode, &o.CollectAmount,
			&o.FetchAmount, &o.FetchAmountVersion, &o.FetchAmountStatus,
			&o.AmountCurrency, &o.EntranceLat, &o.EntranceLng,
			&o.Subtotal, &o.Discount, &o.TipDriver, &o.HolderName, &o.HolderPhone, &o.Origin, &o.WAAmanah, &o.AmanahDirection,
			&o.CustomerElsewhere, &o.PayShamcash); err != nil {
			return nil, err
		}
		// **والاسمُ الأوّلُ للزبون وحده** (قرارُ المالك ٢٠٢٦-١١-٠٥، البند ٥) — كما في
		// `orders.ViewFor` للسائق، **وقبل قلب «إحضار»**. و«لدي توصيلة» اسمُ مستلِمها كاملاً.
		if o.Kind != orders.KindMerchantDelivery {
			// **والعمودُ نفسُه ملاحظةُ الزبون هنا** — لا ملاحظةُ متجر.
			o.CustomerNote, _ = textguard.MaskContacts(o.DriverNote, "***")
			o.DriverNote = ""
			o.CustomerName = textguard.FirstName(o.CustomerName)
			// **وما كتبه الزبونُ بلا رقم تواصل** (البند ١ج) — كما في `orders.ViewFor`،
			// بالقراءة وحدَها والأصلُ للإدارة.
			o.CustomRequest, _ = textguard.MaskContacts(o.CustomRequest, "***")
			o.AddressText, _ = textguard.MaskContacts(o.AddressText, "***")
		}
		if o.ReturnTo != "" {
			s.asReturnTrip(r.Context(), &o)
		} else if o.DeliveryMode == orders.DeliveryModeFetch {
			asFetchTrip(&o)
		}
		o.Items = []driverItem{}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if err := s.attachDriverItems(r.Context(), out); err != nil {
		return nil, err
	}
	if err := s.attachCustomPhotos(r.Context(), out); err != nil {
		return nil, err
	}
	if err := s.attachPayMerchants(r.Context(), out); err != nil {
		return nil, err
	}
	if err := s.attachCommissionAsks(r.Context(), out); err != nil {
		return nil, err
	}
	if err := s.attachSplitStates(r, out); err != nil {
		return nil, err
	}
	if err := s.attachHandovers(r, out); err != nil {
		return nil, err
	}
	if err := s.attachDriverStops(r.Context(), userIDFrom(r), out); err != nil {
		return nil, err
	}
	return out, nil
}

// attachCustomPhotos **صورُ الطلب الخاصّ للسائق** (٢٠٢٦-١١-١١) — استعلامٌ واحدٌ لكلّ القائمة.
func (s *Server) attachCustomPhotos(ctx context.Context, list []driverOrder) error {
	ids := []string{}
	for i := range list {
		list[i].CustomPhotos = []string{}
		if list[i].Kind == "custom" {
			ids = append(ids, list[i].ID)
		}
	}
	got, err := s.orders.CustomPhotoURLs(ctx, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if p, ok := got[list[i].ID]; ok {
			list[i].CustomPhotos = p
		}
	}
	return nil
}

// attachPayMerchants **يُلحق بكلّ طلبٍ ما يدفعه السائقُ للمتاجر عند الاستلام** —
// من حسبة التسوية نفسِها في المحرّك (`orders.PayMerchants`). **ومشوارُ الإرجاع لا
// دفعَ فيه.**
func (s *Server) attachPayMerchants(ctx context.Context, list []driverOrder) error {
	ids := make([]string, 0, len(list))
	for i := range list {
		list[i].PayMerchants = []orders.StorePay{}
		// **والمشترياتُ من متجرٍ تابعٍ كذلك** (قرارُ المالك ٢٠٢٦-١٠-١٥) — الثمنُ ناقصَ العمولة.
		// **وطلبُ الواتساب في النموذج ٢** — الثمنُ ناقصَ عمولة متجرنا (والمحرّكُ يردّ لا شيء لغيره).
		if (list[i].Kind == "standard" || list[i].Kind == "merchant_delivery" ||
			list[i].PartnerMerchantName != "") && list[i].ReturnTo == "" {
			ids = append(ids, list[i].ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	got, err := s.orders.PayMerchants(ctx, s.pg, ids)
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].Kind == "standard" {
			if list[i].TakeFromStores, err = s.orders.TakeFromStores(ctx, s.pg, list[i].ID); err != nil {
				return err
			}
		}
		if p, ok := got[list[i].ID]; ok {
			list[i].PayMerchants = p
			for _, x := range p {
				// **ودفعٌ بالدولار لا يُجمع مع الليرة** (٢٠٢٦-١١-٠٩) — سطرُه بعملته.
				if x.Currency == "" {
					list[i].PayMerchant += x.Amount
				}
			}
		}
	}
	return nil
}

// driverItem **سطرٌ مما يستلمه السائق** — الاسمُ والكميّةُ والخياراتُ بأسمائها.
//
// **والفاتورةُ كاملةً للسائق** (قرارُ المالك ٢٠٢٦-١٠-٣٠): سعرُ البيع للوحدة
// (`unit_price` — ما يدفعه الزبون، لا سعرُ الشراء) · والمشروبُ وصنفُه (`drink_for`) ·
// والخياراتُ بمجموعاتها (`option_list`) — **فيُكتب السطرُ بالقاعدة الواحدة**
// («بوط أسود × 1 نمرة 40 ........ 9,100»). **و`options` النصّيُّ باقٍ** لنسخ السائق القديمة.
type driverItem struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Qty        int            `json:"qty"`
	Options    string         `json:"options"`
	UnitPrice  int64          `json:"unit_price"`
	DrinkFor   *string        `json:"drink_for,omitempty"`
	OptionList []driverOption `json:"option_list"`
	// Returned **رجّعه الزبونُ بعد الاستلام** (قرارُ المالك ٢٠٢٦-١١-٠٣) — سعرُه صفر، لا يُقبض.
	Returned bool `json:"returned,omitempty"`
	// ImageURL و ImageThumbURL **صورةُ الصنف لحظةَ الطلب** (قرارُ المالك ٢٠٢٦-١١-١٢) —
	// يرى السائقُ القميصَ ولونَه لا اسمَه وحدَه.
	ImageURL      *string `json:"image_url,omitempty"`
	ImageThumbURL *string `json:"image_thumb_url,omitempty"`
}

// driverOption **خيارٌ بمجموعته** — بشكل `orders.OptionSnapshot` بلا معرّفٍ ولا فرقِ سعر.
type driverOption struct {
	Group string `json:"group"`
	Name  string `json:"name"`
}

// attachDriverItems **يُلحق بكلّ طلبٍ أصنافَه** — باستعلامٍ واحدٍ للقائمة كلِّها.
func (s *Server) attachDriverItems(ctx context.Context, list []driverOrder) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]string, 0, len(list))
	at := make(map[string]int, len(list))
	for i := range list {
		ids = append(ids, list[i].ID)
		at[list[i].ID] = i
	}
	rows, err := s.pg.Query(ctx, `
		SELECT oi.order_id::text, oi.id::text, oi.name, oi.qty,
		       COALESCE((SELECT string_agg(e->>'name', '، ')
		                 FROM jsonb_array_elements(COALESCE(oi.options, '[]'::jsonb)) e), ''),
		       oi.unit_price, oi.drink_for::text,
		       COALESCE((SELECT jsonb_agg(jsonb_build_object(
		                           'group', COALESCE(e->>'group', ''), 'name', COALESCE(e->>'name', '')))
		                 FROM jsonb_array_elements(COALESCE(oi.options, '[]'::jsonb)) e), '[]'::jsonb),
		       oi.returned, lim.path, lim.thumb_path
		FROM order_items oi LEFT JOIN media lim ON lim.id = oi.image_media_id
		WHERE oi.order_id = ANY($1::uuid[])
		-- **كلُّ صنفٍ ثمّ مشروباتُه** — كما في قراءة الطلب (orders/queries.go).
		ORDER BY oi.order_id, COALESCE(oi.drink_for, oi.id), oi.drink_for IS NOT NULL, oi.id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var it driverItem
		var opts []byte
		if err := rows.Scan(&id, &it.ID, &it.Name, &it.Qty, &it.Options,
			&it.UnitPrice, &it.DrinkFor, &opts, &it.Returned, &it.ImageURL, &it.ImageThumbURL); err != nil {
			return err
		}
		it.ImageURL = media.URLForPtr(it.ImageURL)
		it.ImageThumbURL = media.URLForPtr(it.ImageThumbURL)
		it.OptionList = []driverOption{}
		if err := json.Unmarshal(opts, &it.OptionList); err != nil {
			return err
		}
		if i, ok := at[id]; ok {
			list[i].Items = append(list[i].Items, it)
		}
	}
	return rows.Err()
}

// handleDriverQueue **«طلباتٌ قادمة»** — ما عُرض على هذا السائق في دوره.
//
// # ولم يكن كذلك
//
// كان الشرطُ `offered_driver_id IS NULL OR = أنا` — **فالطلبُ الذي انقضى دورُه
// على الجميع يعود مشاعاً يراه الكلّ ومن سبق أخذ.** وهو **«الأسرعُ التقاطاً»
// بعينه**: النمطُ الذي رفضه المالك.
//
// **فكان النظامُ يقول «بالترتيب» ويعمل «بالأسرع» في كلّ مرّةٍ ينقضي فيها
// الدور** — ولا أحدَ يرى الانتقال، لأنّ الشاشة تُسمّيه «الطابور» في الحالين.
//
// **قرارُ المالك (٢٠٢٦-٠٨-٠٣)**: «نحن الآن نعمل على النظام التلقائيّ لتوزيع
// الطلبات وليس للأسرع التقاطاً» · «أمّا الطابور ألغِه».
//
// # وأين يذهب طلبٌ لم يبقَ له سائق
//
// **إلى العمليات لا إلى المشاع.** يبقى في `dispatching` بلا عرض، **ويظهر
// للإدارة زرُّ الإسناد اليدويّ بعد `orders.manual_assign_after_min`** —
// وينبّهها الحارسُ بـ`no_driver`. **فيدٌ تُسنده خيرٌ من عشرةٍ تتسابق عليه.**
//
// وفي نمط «الأسرع» يبقى السلوكُ القديم — **لأنه هو النمطُ نفسُه.**
func (s *Server) handleDriverQueue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := userIDFrom(r)

	// **والمعلَّقُ لا عروضَ له** (٢٠٢٦-١٠-٠٢) — يُفتح له البابُ ليُكمل طلبَه
	// (`holdingRoutes`) فيردّ فارغاً: **عرضٌ يراه ولا يستطيع قبولَه خداع.**
	var status string
	if err := s.pg.QueryRow(ctx, `SELECT status FROM users WHERE id = $1`, uid).Scan(&status); err != nil {
		s.respondErr(w, err)
		return
	}
	if status != "active" {
		httpx.JSON(w, http.StatusOK, []driverOrder{})
		return
	}

	// **في «بالترتيب» لا يرى السائقُ إلّا ما عُرض عليه باسمه** — و`OfferNext`
	// صار يختار بالقرب، فالطابورُ في هذا الوضع قريبٌ سلفاً.
	//
	// **ومعرّفُ السائق يُمرَّر.** كان `$1` مكتوباً ولا يُمرَّر شيء، فيردّ
	// الاستعلامُ خطأً وتبقى القائمةُ فارغةً بلا كلمة (جردُ ٢٠٢٦-٠٨-٠٩).
	if s.orders.AssignmentMode(ctx) == "rotation" {
		s.scanDriverOrders(w, r, driverOrderSelect+`
			WHERE o.status = 'dispatching' AND o.driver_id IS NULL
			  AND o.offered_driver_id = $1
			ORDER BY o.ready_at NULLS LAST, o.created_at
			LIMIT 50`, uid, staleLocationMinutes)
		return
	}

	// ══════════════════════════════════════════════════════════════════
	// **«للجميع» لم تعد للجميع — بل للمؤهَّلين القريبين** (قرارُ المالك
	// ٢٠٢٦-٠٩-٢٨): يُبثّ الطلبُ فقط لمن هو مؤهَّلٌ حديثُ الموقع داخلَ حلقةِ
	// التوزيع، بنفسِ سياسة توسّعها، **لا لكلّ سائقٍ في المدينة.** والأقربُ أوّلاً.
	// ══════════════════════════════════════════════════════════════════
	//
	// **ومطفأً — أو بلا نقطةِ التقاطٍ للطلب — يعود البثُّ الصِّرف** كما كان.
	//
	// **والشرطُ في المحرّك لا هنا** (`orders.QueueVisibleSQL`) — **ودفعُ العرض
	// يقرؤه نفسَه** فلا يرنّ إلّا لمن يرى الطلبَ في طابوره (٢٠٢٦-١٠-٠٢).
	//
	// **وحدُّ الزبون شرطٌ ثالثٌ في البابين** (قرارُ المالك ٢٠٢٦-١١-٠٥، البند ٤) —
	// `orders.SameCustomerGateSQL`، **والدفعُ وبوّابةُ القبول يقرآنه نفسَه.**
	if !s.orders.ProximityEnabled(ctx) {
		s.scanDriverOrders(w, r, driverOrderSelect+`
			WHERE o.status = 'dispatching' AND o.driver_id IS NULL
			  AND `+orders.QueueBaseSQL("$1::uuid")+s.orders.SameCustomerGateSQL(ctx, "$1::uuid", 3)+`
			ORDER BY o.ready_at NULLS LAST, o.created_at
			LIMIT 50`, uid, staleLocationMinutes)
		return
	}

	// **حلقةٌ تتوسّع بانتظار الطلب** كنظيرتها في الدور:
	// نصفُ القطر = الأوّل + الخطوة × عددِ المُهَل المنقضية، محدوداً بالأقصى.
	// وبلوغُ الأقصى (أو انعدامُ الخطوة) يُسقط شرطَ المسافة — **شبكةُ أمانٍ
	// موثَّقة** فلا يبقى طلبٌ عالقاً في منطقةٍ قليلةِ السائقين.
	dp := s.orders.DispatchProximity(ctx)
	freshLoc := orders.QueueDriverFreshLocSQL("$1::uuid", "$5")
	s.scanDriverOrders(w, r, driverOrderSelect+`
		WHERE o.status = 'dispatching' AND o.driver_id IS NULL
		  AND `+orders.QueueVisibleSQL("$1::uuid", 3)+s.orders.SameCustomerGateSQL(ctx, "$1::uuid", 3)+`
		-- **الأقربُ أوّلاً لمن له موضعٌ حديث، ثمّ الأجهزُ فالأقدم.**
		ORDER BY
		  CASE WHEN `+freshLoc+` IS NOT NULL AND `+orders.DispatchAnchorSQL+` IS NOT NULL
		       THEN ST_Distance(`+freshLoc+`, `+orders.DispatchAnchorSQL+`)
		       ELSE NULL END NULLS LAST,
		  o.ready_at NULLS LAST, o.created_at
		LIMIT 50`,
		uid, staleLocationMinutes, dp.CashLimit, dp.MaxActive, dp.FreshSec,
		dp.MaxM, dp.InitialM, dp.StepM, dp.TimeoutSec)
}

// handleDriverOrders طلباته هو — **المفتوحةُ وحدَها.**
//
// # وطلبٌ مُغلَقٌ ليس مهمّة
//
// قرارُ المالك (٢٠٢٦-٠٨-٠٤): «مهمّاتٌ تفشل التسليم لا يجب أن تبقى بالمهام
// لدى السائق — **خلص، تُعتبر مغلقةً منتهية**».
//
// وكان `failed` يبقى حتى تُحسم بضاعتُه — `returned_at` أو `goods_settled_to`.
// **وشاشةُ السائق شاشةُ «ماذا الآن»**: بطاقةٌ لا فعلَ فيها تزاحم البطاقاتِ
// التي فيها فعل، وهو يقرؤها بيدٍ واحدةٍ على درّاجة.
//
// **والبقاءُ لم يكن يحمي البضاعة أصلاً.** المخرجان اللذان بُني عليهما مسدودان:
//
//	زرُّ السائق «أعدتُ البضاعة»  ←  لمتاجرِ `accepts_returns` وحدَها
//	زرّا الإدارة «حسمُ البضاعة»  ←  410 (`handleSettleGoods` مهجورة)
//
// **فمتجرٌ لا يستردّ يترك بطاقةً لا تُغلق أبداً** — تتراكم في شاشته إلى الأبد
// وهي أوّلُ ما يراه كلَّ صباح. **وأثرٌ لا يُغلق ليس أثراً، هو ركام.**
//
// **والبضاعةُ تُتابَع من جهة المنصة** — أثرُها قائمٌ في `orders` (`returned_at`
// و`goods_settled_to` و`fault`)، **وحسمُها قرارُ من يستلمها في المكتب** لا
// إقرارُ من يحملها. وهذا ما لم يُبنَ بعد (انظر `failure_aftermath.go`).
//
// # إلّا مشوارَ إرجاع البضاعة (قرارُ المالك ٢٠٢٦-١٠-٠٣)
//
// **طلبٌ أُنهي فشلاً والبضاعةُ معه** (`return_to`) يبقى حتّى يضغط «سلّمت البضاعة» —
// **بطاقةٌ فيها فعلٌ واحدٌ وطريقٌ مرسوم**، لا ركام. **ويخرج بالضغطة نفسِها.**
func (s *Server) handleDriverOrders(w http.ResponseWriter, r *http.Request) {
	uid := userIDFrom(r)
	out, err := s.loadDriverOrders(r, driverOrderSelect+`
		WHERE o.driver_id = $1
		  AND (o.closed_at IS NULL
		       OR (o.status = 'failed' AND o.return_to IS NOT NULL AND o.goods_handed_at IS NULL))
		ORDER BY o.created_at`, uid, staleLocationMinutes)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **وموقعُ الزبون المباشر في طلباته هو وحدَها** (قرارُ المالك ٢٠٢٦-١٠-١٦) — لا في
	// الطابور ولا في العروض: **من لم يُسنَد إليه الطلبُ لا يرى أين صاحبُه.**
	s.attachDriverLive(r.Context(), uid, out)
	s.attachDriverMapPrecision(r.Context(), uid, out)
	httpx.JSON(w, http.StatusOK, out)
}

// driverPickupPointSQL **أين يستلم السائق** — البديلةُ إن وُجدت، **وفي «إحضار» نقطةُ العنوان**
// (مجهولةً إن لم تُحدَّد)، وإلّا المتجر. (قرارُ المالك ٢٠٢٦-١٠-١٥.)
const driverPickupPointSQL = `COALESCE(o.pickup_override,
	CASE WHEN o.kind = 'merchant_delivery' AND o.delivery_mode = 'fetch'
	     THEN CASE WHEN o.dropoff_known THEN o.dropoff END
	     ELSE m.location END)`

// asFetchTrip **«إحضار»: الوقفتان مقلوبتان** (قرارُ المالك ٢٠٢٦-١٠-١٥).
//
// **العنوانُ المكتوبُ مكانُ الاستلام والمتجرُ الوجهة** — فيُكتب كلٌّ في حقول طوره: الاستلامُ
// في `merchant_name`/`merchant_phone`/`pickup_address`/`nav_*` (من `driverPickupPointSQL`)،
// والتسليمُ في `customer_name`/`recipient_phone`/`address_text`/`lat`/`lng`. **فيرسم التطبيقُ
// الطريقَ ويُعلن الوصولَ ويُظهر الاتّصالَ الصحيحَ في كلّ طورٍ** بلا شاشةٍ ثانية.
func asFetchTrip(o *driverOrder) {
	pickupName, pickupPhone, pickupAddr := o.CustomerName, o.RecipientPhone, o.AddressText
	storePhone := ""
	if o.MerchantPhone != nil {
		storePhone = *o.MerchantPhone
	}
	o.CustomerName, o.RecipientPhone, o.AddressText = o.MerchantName, storePhone, o.storeAddr
	o.MerchantName, o.PickupAddress = pickupName, pickupAddr
	o.MerchantPhone = nil
	if pickupPhone != "" {
		o.MerchantPhone = &pickupPhone
	}
	o.Lat, o.Lng, o.DropoffKnown = 0, 0, false
	if o.storeLat != nil && o.storeLng != nil {
		o.Lat, o.Lng, o.DropoffKnown = *o.storeLat, *o.storeLng, true
	}
}

// asReturnTrip **يحوّل صفَّ مشوار الإرجاع إلى وجهته** — المكتبُ أو المتجر.
//
// **والوجهةُ في حقول الباب نفسِها** (`lat`/`lng`/`address_text`/`dropoff_known`): التطبيقُ
// يرسم طريقَه إليها كما يرسمه إلى الزبون، **فلا يبقى عنوانُ زبونٍ رفض على شاشته.**
// **ولا نقطةَ استلام** — المشوارُ ساقٌ واحدة. **ولا نقدَ يُقبض** — الطلبُ أُنهي.
func (s *Server) asReturnTrip(ctx context.Context, o *driverOrder) {
	p := s.orders.ReturnPointFor(ctx, o.ReturnTo, o.MerchantName, o.storeAddr, o.storeLat, o.storeLng)
	o.ReturnLabel = p.Label
	o.AddressText = p.Address
	o.Lat, o.Lng, o.DropoffKnown = 0, 0, false
	if p.Lat != nil && p.Lng != nil {
		o.Lat, o.Lng, o.DropoffKnown = *p.Lat, *p.Lng, true
	}
	o.NavLat, o.NavLng = nil, nil
	o.PickupLat, o.PickupLng = nil, nil
	o.CustomerName, o.RecipientPhone = "", ""
	o.CashDue = 0
	o.LegM, o.ToPickupM = -1, -1
}

// handleDriverAccept يأخذ السائق طلباً من الطابور.
func (s *Server) handleDriverAccept(w http.ResponseWriter, r *http.Request) {
	uid := userIDFrom(r)
	orderID := chi.URLParam(r, "id")

	// **وطلبٌ صار له أصلاً يُردّ قبولاً لا «سبقك»** (بلاغُ المالك ٢٠٢٦-١١-٢٣: «سبقك شخص آخر
	// مع أنّ الطلب عند نفس السائق») — أسندته العمليّاتُ إليه والكرتُ ما زال أمامه، أو وصل
	// قبولُه الأوّل وضاع جوابُه فضغط ثانيةً. **وعند غيره يبقى «سبقك» كما كان.**
	var mine bool
	if err := s.pg.QueryRow(r.Context(), `
		SELECT EXISTS (SELECT 1 FROM orders WHERE id::text = $1 AND driver_id = $2::uuid AND closed_at IS NULL)`,
		orderID, uid).Scan(&mine); err != nil {
		s.respondErr(w, err)
		return
	}
	if mine {
		o, err := s.orders.GetByID(r.Context(), orderID)
		if err != nil {
			s.respondErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, s.driverReplyView(r, o))
		return
	}

	var onShift, offeredToMe bool
	var active int
	var cashDue int64
	// **ولا يُقرأ `held` هنا ولا السقف** — **صارا شأنَ `cashbox` وحدَه**
	// (`D7`): **يُقرآن داخلَ المعاملة بعد القفل**، **وقراءةٌ قبله
	// تشيخ قبل أن تُستعمل.**
	if err := s.pg.QueryRow(r.Context(), `
		SELECT u.on_shift,
		       COALESCE((SELECT cash_due FROM orders WHERE id = $2), 0),
		       (SELECT count(*) FROM orders o WHERE o.driver_id = u.id AND o.closed_at IS NULL),
		       -- **أعُرض عليه هذا الطلبُ بعينه؟**
		       COALESCE((SELECT o.offered_driver_id = u.id AND o.offer_expires_at > now()
		                 FROM orders o WHERE o.id = $2), false)
		FROM users u WHERE u.id = $1`, uid, orderID).
		Scan(&onShift, &cashDue, &active, &offeredToMe); err != nil {
		s.respondErr(w, err)
		return
	}
	if !onShift {
		s.respondErr(w, errNotOnShift)
		return
	}
	// **وطلبٌ بعدّة محطّات لنسخةٍ تعرف المحطّات** (§5.5) — حزامٌ فوق بوّابة التحديث.
	if s.driverBuildBelowStops(r) && s.orders.StopsOf(r.Context(), orderID) > 1 {
		s.respondErr(w, orders.ErrStopRequired)
		return
	}
	// سقفُ ما بيده: كان يأخذ ما شاء ما دام السقف النقدي يتّسع — والسقف النقدي
	// لا يمنع تكديس الطلبات الصغيرة. وخمسةُ طلبات بيد سائقٍ واحد تعني أربعة
	// زبائن ينتظرون ساعة.
	//
	// ══════════════════════════════════════════════════════════════════
	// **وما عُرض عليه بعينه يُقبَل ولو بلغ سقفَه**
	// ══════════════════════════════════════════════════════════════════
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٣: «السقف ١… ولكن إذا أتى طلبٌ على نفس
	//  مساره يُسنَد إليه بشكلٍ تلقائيّ».)
	//
	// **والعرضُ لا يقع إلّا بعد أن تُفحَص شروطُه** — طريقُ المسار يشترط
	// متجراً على بعد ثمانمئة متر، وزبوناً في الجهة نفسِها، **وألّا يكون
	// قد تجاوز المتجر.** فما عبر ذلك الباب **مسموحٌ بالتعريف.**
	//
	// **ولو مُنع هنا لَبقي العرضُ معروضاً ولا يُقبَل** — يرنّ في هاتفه
	// ويُردّ عند الضغط، **فيقرأ العطبَ ولا يفهمه.**
	//
	// **والسقفُ يبقى على ما ينتزعه من الطابور بيده** — وهو الفرق:
	// المعروضُ اختارته المنصّةُ له، والمنتزَعُ اختاره هو.
	// **والعددُ لا يُقرأ هنا للحكم** — **قراءةٌ قبل القفل تشيخ قبل
	// أن تُستعمَل**: **مئةُ جولةٍ من مئةٍ تجاوزت السقف** (`D24`).
	// **والحكمُ صار تحت القفل في `AdmitDriverTx`.**
	//
	// **ويبقى الاستثناءُ كما هو**: **ما عُرض عليه بعينه يُقبَل ولو
	// بلغ سقفَه** (قرارُ المالك ٢٠٢٦-٠٨-١٣) — **ويُمرَّر سالباً.**
	activeMax := s.settings.GetInt(r.Context(), "drivers.max_active_orders")
	if offeredToMe {
		activeMax = -1
	}
	_ = active
	// السقف يُفحص **قبل** القبول لا عند التسليم: رفضٌ عند الباب أرحم من طلبٍ
	// يحمله ثم يعجز عن إقفاله.
	//
	// ══════════════════════════════════════════════════════════════════
	// **و`held` نصفُ التعرّض لا كلُّه** — `D7`
	// ══════════════════════════════════════════════════════════════════
	//
	// **وكان الفحصُ `held + cashDue`** — **و`held` لا يرتفع إلّا عند
	// التحصيل**: **فطلباتٌ أُسنِدت إليه ولم تُسلَّم بعدُ تُقرأ صفراً.**
	// **قيس: ثلاثةٌ بأربعين ألفاً مرّت كلُّها والسقفُ مئة.**
	//
	// **والحكمُ صار من مصدرٍ واحد** — `cashbox.GuardTx`، **يناديه
	// الإسنادُ الإداريُّ كذلك.**
	//
	// **والفحصُ والانتزاعُ في معاملةٍ واحدةٍ بقفلِ سائق**: **قراءةٌ
	// ثمّ كتابةٌ بلا قفلٍ تمرّان معاً** — **وشرطُ `driver_id IS NULL`
	// يحرس الطلبَ لا السائق**، فطلبان مختلفان لا يتزاحمان عليه.
	// **والسقفُ يُقرأ قبل فتح المعاملة** — **وقراءتُه داخلَها تطلب
	// اتّصالاً ثانياً والأوّلُ في اليد** (`XG-46`).
	// **وكلُّ ما يُقرأ من المَسبَح يُقرأ قبل الفتح** — **السقفُ ونمطُ
	// الإسناد معاً.** **ونمطُ الإسناد كان يُقرأ بينهما فجمد الباب**
	// (`TestXG46_DriverAcceptNeedsOneConnection` أمسكه).
	cashLimit := s.cashbox.Limit(r.Context())
	// **ومن ترك هذا الطلبَ لا يأخذه ثانيةً** (قرارُ المالك مساءَ ٢٠٢٦-١٠-٠٢) —
	// **والطابورُ يحجبه عنه** (`orders.QueueBaseSQL`)، **وهذا لمن نادى مباشرةً.**
	var left bool
	if err := s.pg.QueryRow(r.Context(), `
		SELECT COALESCE((SELECT $2::uuid = ANY(excluded_drivers) FROM orders WHERE id = $1), false)`,
		orderID, uid).Scan(&left); err != nil {
		s.respondErr(w, err)
		return
	}
	if left {
		s.respondErr(w, errDriverExcluded)
		return
	}
	own := `AND (offered_driver_id IS NULL OR offered_driver_id = $2)`
	if s.orders.AssignmentMode(r.Context()) == "rotation" {
		own = `AND offered_driver_id = $2`
	}

	// **وإعداداتُ بوّابة «الأسرع» تُقرأ قبل المعاملة** — قراءتُها من المسبح وهي
	// ممسكةٌ بوصلةٍ تطلب وصلةً ثانيةً فيجمد القبولُ تحت الضغط (`XG46`).
	gateQueue := !offeredToMe && s.orders.AssignmentMode(r.Context()) != "rotation"
	cond := orders.QueueBaseSQL("$1::uuid")
	args := []any{uid, orderID}
	if gateQueue && s.orders.ProximityEnabled(r.Context()) {
		dp := s.orders.DispatchProximity(r.Context())
		cond = orders.QueueVisibleSQL("$1::uuid", 3)
		args = append(args, dp.CashLimit, dp.MaxActive, dp.FreshSec,
			dp.MaxM, dp.InitialM, dp.StepM, dp.TimeoutSec)
	}
	// **وحدُّ الزبون شرطُ الطابور نفسُه** (البند ٤) — **ويُبنى هنا قبل الفتح.**
	if gateQueue {
		cond += s.orders.SameCustomerGateSQL(r.Context(), "$1::uuid", 3)
	}
	tx, err := s.pg.Begin(r.Context())
	if err != nil {
		s.respondErr(w, err)
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	// **والحارسان تحت قفلٍ واحدٍ لصاحبهما** — `D7` و`D24`.
	if err := s.orders.AdmitDriverTx(r.Context(), tx, uid, orders.Admission{
		CashDue: cashDue, CashLimit: cashLimit, ActiveMax: activeMax, OrderID: orderID,
	}); err != nil {
		// **ورسالةُ السائق رسالتُه** — «النقد الذي بذمتك بلغ السقف»
		// **لا رسالةَ المكتب عنه**، والعقدُ قائمٌ لا يُبدَّل هنا.
		//
		// **وسقفُ الطلبات رمزُه رمزُه** — `too_many_active_orders`.
		//
		// **والتأخّرُ بالتسليم سببُه سببُه** (قرارُ المالك ٢٠٢٦-١٠-١٥) — `cash_overdue`:
		// «تأخّرت بتسليم المصاري»، **لا «بلغت سقف النقد» لسائقٍ تحت سقفه.**
		//
		// **وما سواهما عطبٌ حقيقيّ** (قاعدةٌ أو قفل) — **يُردّ عطباً لا «بلغت السقف»**:
		// كان كلُّ خطأٍ يُقرأ سقفاً، **فيُسلّم السائقُ صندوقَه ليعالج انقطاعَ قاعدة.**
		switch {
		case errors.Is(err, orders.ErrTooManyActive):
			s.respondErr(w, errTooManyActive)
		case errors.Is(err, cashbox.ErrCashOverdue):
			s.respondErr(w, cashbox.ErrCashOverdue)
		case errors.Is(err, cashbox.ErrLimitExceed):
			s.respondErr(w, errCashLimitFull)
		default:
			s.respondErr(w, err)
		}
		return
	}
	// **ولا يُقبل إلّا ما عُرض عليه الآن** (فحصُ الهجوم ٢٠٢٦-١٠-٠٥، بموافقة المالك):
	// «الإخفاءُ في قائمةٍ ليس منعاً» — كان سائقٌ خارجَ الحلقة أو بموضعٍ شائخٍ أو
	// تخطّى العرضَ يأخذ بمعرّفه طلباً لا يراه، فيسبق القريبَ. **والعرضُ في
	// «للجميع» هو الطابورُ نفسُه**، فيُسأل بشرطه؛ **وما عُرض عليه باسمه يمرّ.**
	// **وبعد الحكم بالنقد والعدد** — فسببُهما يصل السائقَ باسمه لا «أُخذ».
	if gateQueue {
		var visible bool
		if err := tx.QueryRow(r.Context(), `
			SELECT EXISTS (SELECT 1 FROM orders o
			               LEFT JOIN merchants m ON m.id = o.merchant_id
			               WHERE o.id = $2 AND o.status = 'dispatching' AND o.driver_id IS NULL
			                 AND `+cond+`)`, args...).Scan(&visible); err != nil {
			s.respondErr(w, err)
			return
		}
		if !visible {
			s.respondErr(w, errOrderTaken)
			return
		}
	}

	// **والحارسُ نفسُه في القبول لا في العرض وحده.**
	//
	// شاشةٌ لا تعرض الطلبَ لا تمنع من ينادي الواجهةَ البرمجية مباشرةً —
	// **وحجبٌ في العرض وحدَه وعدٌ بحجب.** (و`own` تُبنى فوق.)

	// **الإسناد ذرّي**: الشرط `driver_id IS NULL` داخل التحديث نفسه. سائقان
	// يضغطان معاً — أحدهما يُحدّث صفّاً والآخر يجد صفراً. ولو فُحص ثم حُدّث
	// لأخذاه معاً.
	//
	// **والدورُ شرطٌ في التحديث لا فحصٌ قبله**: سائقٌ يرى الطلبَ في لحظة
	// انتقال الدور إليه ثم ينقضي وهو يضغط — الشرطُ هنا يمنعه، والفحصُ قبله
	// يسمح به.
	tag, err := tx.Exec(r.Context(), `
		UPDATE orders SET driver_id = $2, updated_at = now(),
		    offered_driver_id = NULL, offer_expires_at = NULL
		WHERE id = $1 AND driver_id IS NULL AND status = 'dispatching'
		  `+own, orderID, uid)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		s.respondErr(w, errOrderTaken)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		s.respondErr(w, err)
		return
	}

	// **من أخذ طلباً هبط إلى آخر الصفّ** — وهو ما يجعل الترتيبَ يُصحّح نفسه
	// بلا دفترٍ يمسكه أحد.
	if _, err := s.pg.Exec(r.Context(),
		`UPDATE users SET last_assigned_at = now() WHERE id = $1`, uid); err != nil {
		s.logger.Error("الترتيب: تعذّر تحديث آخر إسناد", "driver", uid, "error", err)
	}

	o, err := s.orders.Transition(r.Context(), uid, []string{"driver"}, orderID, orders.StAssigned, "")
	if err != nil {
		// تراجعٌ عن الإسناد: لولاه لبقي الطلب محجوزاً لسائقٍ لم يقبله المحرّك
		_, _ = s.pg.Exec(r.Context(),
			`UPDATE orders SET driver_id = NULL WHERE id = $1 AND driver_id = $2`, orderID, uid)
		s.respondErr(w, err)
		return
	}
	// **وحمولةُ السائق لا الطلبُ الخامّ** (٢٠٢٦-١٠-٠٦: كان الردُّ يحمل رقمَ الزبون).
	httpx.JSON(w, http.StatusOK, s.driverReplyView(r, o))
}

// handleDriverTransition ينقل الطلب في مساره — والمحرّك يحكم ما يُسمح.
func (s *Server) handleDriverTransition(w http.ResponseWriter, r *http.Request) {
	orderID := chi.URLParam(r, "id")
	req, err := decode[struct {
		To   string `json:"to"`
		Note string `json:"note"`
		// Reason رمزٌ من `FailReasons` — **يلزم عند التعذّر**، ومنه يُشتقّ
		// الذنبُ الذي يقرّر التعويض.
		Reason string `json:"reason"`
		// DeliveryCode **كودُ التسليم من الزبون** — يلزم مع «سُلّم» إن كان على الطلب كود
		// (قرارُ المالك ٢٠٢٦-١٠-٠٦، `delivery_code.go`).
		DeliveryCode string `json:"delivery_code"`
		// Stop **محطّةُ الخطوة** (معرّفُ المتجر) — «وصلت»/«استلمت» في طلبٍ بعدّة محطّات.
		Stop string `json:"stop"`
		// Shamcash **ما حوّله الزبون على شام كاش المالك** مع «سُلّم» (قرارُ المالك ٢٠٢٦-١١-١٠) —
		// `{currency: SYP|USD, amount}`، **وقد يكون جزءاً والباقي نقد.** وغيابُه: كلُّه نقد (والتطبيقُ
		// القديم لا يرسله). **سجلٌّ جانبيٌّ لا يمسّ الدفترَ ولا صندوقَ السائق** (`internal/shamcash`).
		Shamcash *shamcashClaim `json:"shamcash"`
		// StoreCommission **جوابُ «نقّصت العمولة؟»** مع «استلمت» (قرارُ المالك ٢٠٢٦-١٢-٠٢) — والنسخةُ القديمة
		// لا ترسله فتمضي كما كانت.
		StoreCommission *orders.CommissionAnswer `json:"store_commission"`
	}](r)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	var sham *shamcashUnits
	if req.To == orders.StDelivered && req.Shamcash != nil {
		if sham, err = req.Shamcash.units(); err != nil {
			s.respondErr(w, err)
			return
		}
	}
	if !s.driverOwnsOrder(r, orderID) {
		// **وإعادةُ «تعذّر» عند المتجر بعد ضياع ردّها** — الطلبُ عاد إلى المكتب
		// فلم يعد له، **وخطوتُه ثبتت.**
		if s.replayOwnTransition(w, r, orderID, req.To) {
			return
		}
		s.respondErr(w, errNotYourOrder)
		return
	}
	// **وفي الطلب بعدّة محطّات «وصلت» و«استلمت» لمحطّةٍ بعينها** (`orders.StopArrive`/`StopPickup`) —
	// **وبلا محطّةٍ ٤٢٦** (G3). **وطلبُ المتجر الواحد يتجاهل `stop`** كما كان.
	if (req.To == orders.StAtPickup || req.To == orders.StPickedUp) && s.orders.StopsOf(r.Context(), orderID) > 1 {
		var o *orders.Order
		var err error
		if req.To == orders.StAtPickup {
			o, err = s.orders.StopArrive(r.Context(), userIDFrom(r), orderID, req.Stop)
		} else {
			o, err = s.orders.StopPickup(r.Context(), userIDFrom(r), orderID, req.Stop)
		}
		if err != nil {
			s.respondErr(w, err)
			return
		}
		httpx.JSON(w, http.StatusOK, s.driverReplyView(r, o))
		return
	}
	// **سببٌ مصنَّفٌ لا نصٌّ حرّ.**
	//
	// كُتب في تجربةٍ حيّة «الزبون لا يقبل او رفض او لم اجد احد او العنوان
	// وهمي» — **أربعةُ أحكامٍ في سطر**، وأحدُها يستوجب مراجعةَ زبونٍ والآخر
	// لا يستوجب شيئاً. **ونصٌّ حرٌّ لا يُعدّ ولا يُقاس.**
	//
	// **وبلاغُ المرحلة ليس فشلاً** (قرارُ المالك ٢٠٢٦-١٠-٠٢): تطبيقٌ لم يُحدَّث
	// يعرض «الطلبُ غيرُ جاهز» بين أسباب التعذّر ويرسله فشلاً — **فيُسجَّل بلاغاً
	// والطلبُ كما هو**، لا يُردّ ولا يُحرَّر السائق.
	if req.To == orders.StFailed && orders.IsStageReport(req.Reason) {
		s.driverStageReport(w, r, orderID, req.Reason, req.Note)
		return
	}
	if req.To == orders.StFailed && orders.FaultOf(req.Reason) == "" {
		s.respondErr(w, errBadFailReason)
		return
	}
	// **ما لا يُستدرَك يلزمه سبب — والسائقُ كالعمليات في هذا.**
	//
	// كان الحارسُ على اللوحة وحدها، فيُفشل السائقُ طلباً بلا كلمة. و«فشل»
	// بلا سبب تُقرأ على وجوهٍ: أالزبونُ لم يردّ؟ أالمطعمُ مغلق؟ أالسائق
	// تعب؟ — **ثلاثةُ أخطاءٍ في ثلاث جهاتٍ يُخفيها لفظٌ واحد.**
	//
	// **والرمزُ المصنَّفُ يُغني عن النصّ.**
	//
	// الحارسان معاً كانا يطلبان شيئين عن واقعةٍ واحدة: رمزاً **وكلمةً**. وهو
	// خلافُ ما قرّرناه في `failreasons.go` بالحرف — «تفصيلُ ما وقع يبقى في
	// نصٍّ **اختياريّ** بجانب السبب: القائمةُ تُصنّف والنصُّ يشرح».
	//
	// **ومن أُلزم بالكتابة على درّاجةٍ تحت الشمس كتب حرفاً ليمرّ** — فيمتلئ
	// الحقلُ بـ«1» و«.» و«اا»، **ويصير الإلزامُ ضجيجاً يُفسد ما جُمع.** وقد
	// وقع فعلاً: `#1004` سببُه المحفوظ «1».
	note := strings.TrimSpace(req.Note)
	if requiresReason[req.To] && note == "" && req.Reason == "" {
		s.respondErr(w, errReasonRequired)
		return
	}

	// **ولا «سُلّم» بلا إثبات.**
	//
	// قاعدتُنا أنّ الزبونَ يُصدَّق أوّلَ مرّة — **وقاعدةٌ بلا دليلٍ تكلفةٌ بلا
	// سقف.** والإثباتُ صورةٌ بموقعٍ ووقت، **أو كلمةٌ تقول لماذا تعذّرت.**
	if req.To == orders.StDelivered {
		// **ولا تسليمَ والبلاغُ مفتوح** (المالك ٢٠٢٦-١٠-٢٢: «السائق مايقدر يسلم والبلاغ
		// مفتوح») — بلّغ عند الباب فالقرارُ للإدارة: «سلّم الآن» أو العودة. **وبلاغٌ بعد أمرٍ
		// سابقٍ يعيد الانتظار.**
		if v := s.orders.DoorViewOf(r.Context(), orderID); v.ReportCode != "" && v.ReportAt != nil &&
			(v.InstructionAt == nil || v.ReportAt.After(*v.InstructionAt)) {
			s.respondErr(w, errDoorReportPending)
			return
		}
		// **ولا تسليمَ وطلبُ تعديلٍ بانتظار المكتب** (قرارُ المالك ٢٠٢٦-١١-١٠) — الزبون يدفع السعر
		// الحقيقي الأخير: المكتب يقرّر، أو الكابتن يسحب طلبه.
		if pending, err := s.orders.HasPendingEditRequest(r.Context(), orderID); err != nil {
			s.respondErr(w, err)
			return
		} else if pending {
			s.respondErr(w, orders.ErrEditRequestPendingDeliver)
			return
		}
		if err := s.requireProofBeforeDelivery(r, orderID); err != nil {
			s.respondErr(w, err)
			return
		}
		// **وكودُ التسليم بعد الإثبات** — فلا تُستهلك محاولةٌ في نداءٍ يسقط لغيرها.
		if err := s.requireDeliveryCode(r.Context(), orderID, req.DeliveryCode); err != nil {
			s.respondErr(w, err)
			return
		}
	}

	// **موقعُ الزبون المباشر يُقرأ قبل «سُلّم»** (قرارُ المالك ٢٠٢٦-١١-١٥) — زنادُ
	// `orders_clear_live_location` يمحوه في معاملة التسليم نفسِها، فلا يبقى بعدها ما يُقرأ.
	var liveAtDoor *orders.LivePoint
	if req.To == orders.StDelivered {
		liveAtDoor = s.customerLiveAtDelivery(r.Context(), orderID)
	}

	// **وشام كاش في معاملة التسليم نفسِها** — يثبت معه أو يسقط معه، **وإعادةُ النداء لا تكرّره**
	// (صفٌّ واحدٌ لكلّ طلب). **ولا يُمسّ المال**: السائقُ يسلّم المكتبَ المبلغَ كاملاً كالعادة.
	var hook func(context.Context, dbtx.Querier) error
	if sham != nil {
		driverID := userIDFrom(r)
		hook = func(ctx context.Context, q dbtx.Querier) error {
			return shamcash.RecordTransfer(ctx, q, orderID, driverID, sham.Currency, sham.Amount)
		}
	}
	// **وجوابُ العمولة يُحفظ في معاملة «استلمت» نفسِها** — يثبت معها أو يسقط معها.
	if req.To == orders.StPickedUp {
		driverID, required := userIDFrom(r), s.storeCommissionRequired(r)
		hook = func(ctx context.Context, q dbtx.Querier) error {
			return s.orders.RecordStoreCommissionTx(ctx, q, orderID, driverID, req.StoreCommission, required)
		}
	}
	o, err := s.orders.TransitionWithReasonHook(r.Context(), userIDFrom(r), []string{"driver"},
		orderID, req.To, clip(note, 300), req.Reason, hook)
	if err != nil {
		if errors.Is(err, orders.ErrBadTransition) && s.replayOwnTransition(w, r, orderID, req.To) {
			return
		}
		s.respondErr(w, err)
		return
	}
	// **«هون عنوانك الصح؟»** (٢٠٢٦-١٠-٢١) — سُلّم بعيداً عن دبّوسه فيُسأل الزبون.
	if req.To == orders.StDelivered {
		s.suggestFromDelivery(r.Context(), orderID, liveAtDoor)
		// **ودعوةُ التطبيق لزبون الواتساب غير المسجّل** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — مرّة وحدة للرقم.
		s.sendWAAppInvite(context.WithoutCancel(r.Context()), orderID)
	}
	// **«وصلت» في طلب الواتساب ⇒ البوتُ يُخبر الزبون** (قرارُ المالك ٢٠٢٦-١١-٠٨) — بانتظاره كرسالة المبالغ.
	if req.To == orders.StAtDropoff {
		s.sendWhatsAppArrived(context.WithoutCancel(r.Context()), orderID)
	}
	// **وحمولةُ السائق لا الطلبُ الخامّ** (٢٠٢٦-١٠-٠٦: كان الردُّ يحمل رقمَ الزبون).
	httpx.JSON(w, http.StatusOK, s.driverReplyView(r, o))
}

// sendWhatsAppArrived **«سائق رحّال غو وصل إلى موقعك»** لزبون طلب الواتساب — ولغيره لا شيء.
func (s *Server) sendWhatsAppArrived(ctx context.Context, orderID string) {
	phone, ok, err := s.orders.WhatsAppArrivedNotice(ctx, orderID)
	if err != nil {
		s.logger.Warn("طلب واتساب: قراءةُ رسالة الوصول سقطت", "order", orderID, "error", err)
		return
	}
	if !ok {
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if !s.sendText(sendCtx, phone, orders.WhatsAppArrivedText) {
		s.logger.Warn("طلب واتساب: رسالةُ الوصول لم تصل للزبون", "order", orderID)
	}
}

// errDoorReportPending **بلاغُ الباب ينتظر قرار الإدارة** — فلا يُسلَّم قبله.
var errDoorReportPending = httpx.NewError(http.StatusConflict, "door_report_pending", "errors.door_report_pending")

// replayOwnTransition **إعادةُ خطوةٍ ثبتت وضاع ردُّها** (٢٠٢٦-١٠-٠٢).
//
// **تطبيقٌ أرسل «استلمت» فانقطعت الشبكةُ قبل الردّ** — يُعيدها بالمفتاح نفسِه
// (`Idempotency-Key`) **فيُردّ عليه بالطلب كما هو الآن لا بـ«انتقالٌ غيرُ
// جائز».** والسجلُّ يشهد أنّها خطوتُه هو (`orders.RepeatsOwnTransition`).
//
// **ولا يُعاد بلا مفتاح**: نسخةٌ قديمةٌ لا ترسله تُردّ كما كانت، **وضغطةٌ ثانيةٌ
// متعمَّدةٌ على زرٍّ قديمٍ تبقى خطأً يُقال.**
func (s *Server) replayOwnTransition(w http.ResponseWriter, r *http.Request, orderID, to string) bool {
	if strings.TrimSpace(r.Header.Get(idempotencyHeader)) == "" || to == "" {
		return false
	}
	if !s.orders.RepeatsOwnTransition(r.Context(), orderID, userIDFrom(r), to) {
		return false
	}
	o, err := s.orders.GetByID(r.Context(), orderID)
	if err != nil {
		return false
	}
	w.Header().Set("Idempotent-Replay", "true")
	// **وحمولةُ السائق لا الطلبُ الخامّ** (٢٠٢٦-١٠-٠٦: كان الردُّ يحمل رقمَ الزبون).
	httpx.JSON(w, http.StatusOK, orders.ViewFor(orders.AudienceDriver, o))
	return true
}

// ══════════════════════════════════════════════════════════════════════
// **رفضُ العرض — «موافق» و«رفض» لا «خذ الطلب» وحدَها**
// ══════════════════════════════════════════════════════════════════════
//
// (قرارُ المالك ٢٠٢٦-٠٨-١٢.)
//
// **وكان الرفضُ صمتاً** — يترك العرضَ حتّى تنقضي مهلتُه. **والزبونُ يقف
// دقيقةً بلا سبب**، والسائقُ يعرف في الثانية الأولى أنّه لا يريده.
//
// **ومعناه يختلف بالنمط**: في «بالدور» ينقل الدورَ فوراً، **وفي
// «للجميع» يخفي الطلبَ عن شاشته ويبقى لغيره** — ومن رآه ولا يريده لا
// يريد أن يقرأه في كلّ تحديث.
func (s *Server) handleDriverDecline(w http.ResponseWriter, r *http.Request) {
	if err := s.orders.DeclineOffer(r.Context(), chi.URLParam(r, "id"), userIDFrom(r)); err != nil {
		s.respondErr(w, err)
		return
	}
	s.audit(r, "driver.offer_declined", "order", chi.URLParam(r, "id"), nil)
	s.touch("order", "ops")
	httpx.JSON(w, http.StatusOK, map[string]any{"declined": true})
}

// ══════════════════════════════════════════════════════════════════════
// handleDriverRelease **تركُ الطلب قبل الاستلام — بسببٍ وكلمة** (قرارُ المالك
// مساءَ ٢٠٢٦-١٠-٠٢، البند ٢)
// ══════════════════════════════════════════════════════════════════════
//
// «مجرّد ما ينطلق السائق ما يصير ينعاد للطابور.» **فلا زرَّ «أعد إلى الطابور»** —
// **إلّا «لدي مشكلة» قبل الاستلام** بسببٍ من ثلاثة (`orders.ReleaseReasons`:
// تعطّلت الدرّاجة · حادث · ظرفٌ قاهر) **وكلمةٍ تشرحه.** وبعد الاستلام بابُه
// الطارئ (`/emergency`).
//
// # وثلاثةُ أشياءَ تقع معه
//
//	الطلبُ   ←  إلى الطابور، **ولا يعود إليه أبداً** — ولو لم يوجد غيرُه
//	           (`excluded_drivers`)؛ يبقى في الطابور والإدارةُ تعلم
//	دوامُه   ←  يُغلَق وحدَه — من تعطّلت درّاجتُه لا يُعرض عليه
//	المكتبُ  ←  يُنبَّه بالسبب والكلمة
//
// **ولا سطرَ اعتذارٍ في حديث الزبون بعد اليوم** (البند ٣): «اعتذر: تعذّر عليّ
// إكمالُ طلبك» حُذف. **ويُخبَر الزبونُ بإشعارٍ من المنصّة لا بسطرٍ من السائق**
// (قرارُ المالك ٢٠٢٦-١٠-٠٤ — غرفةُ الطوارئ): «طرأ ظرفٌ على السائق، ونرسل لك سائقاً آخر الآن».
func (s *Server) handleDriverRelease(w http.ResponseWriter, r *http.Request) {
	orderID := chi.URLParam(r, "id")
	if !s.driverOwnsOrder(r, orderID) {
		s.respondErr(w, errNotYourOrder)
		return
	}
	// **وجسمٌ فارغٌ من نسخةٍ قديمةٍ يُقرأ «بلا سبب»** — فيُردّ بما ينقصه لا بخطأٍ عامّ.
	req, _ := decode[struct {
		Reason string `json:"reason"`
		Note   string `json:"note"`
	}](r)
	var reason, note string
	if req != nil {
		reason = strings.TrimSpace(req.Reason)
		note = clip(strings.TrimSpace(req.Note), 300)
	}
	uid := userIDFrom(r)
	ctx := r.Context()

	var status string
	var number int64
	if err := s.pg.QueryRow(ctx,
		`SELECT status, number FROM orders WHERE id = $1`, orderID).Scan(&status, &number); err != nil {
		s.respondErr(w, httpx.ErrNotFound)
		return
	}
	if status != orders.StAssigned && status != orders.StAtPickup {
		s.respondErr(w, errReleaseWrongStage)
		return
	}
	if _, ok := orders.ReleaseReasonAt(reason, status); !ok || note == "" {
		s.respondErr(w, errReleaseReasonRequired)
		return
	}
	// **وبيده بضاعةُ محطّة — قبل أن يُغلق دوامُه أو يُقفل** (§5.3): **الحادثُ طارئٌ بعد الاستلام
	// بلا انتقال، وما سواه مرفوضٌ بلا أثر** (`stops_in_hand`) — المكتبُ يقرّر.
	if s.orders.GoodsInHand(ctx, orderID) {
		if reason != "accident" {
			s.respondErr(w, orders.ErrStopsInHand)
			return
		}
		s.releaseWithGoods(w, r, orderID, number, note)
		return
	}

	// **ودوامُه يُغلَق قبل الترك لا بعده** — الترتيبُ يقرأ `on_shift`، **والتركُ
	// يعرض الطلبَ فوراً** (وهو الدرسُ نفسُه في الطارئ). **ويُكتب سببُه** في سجلّ الدوام.
	closedShift, err := shifts.Close(ctx, s.pg, uid, shifts.ReasonRelease)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	// **وبعد الحادث لا يفتح دوامَه حتّى تؤكّد العمليّاتُ أنّه بخير** (قرارُ المالك ٢٠٢٦-١٠-٠٤).
	if reason == "accident" {
		s.lockDriverAfterAccident(ctx, uid)
	}
	// **والاستثناءُ والأثرُ في معاملة الترك** — فالعرضُ التالي بعد التثبيت يقرؤه.
	hook := func(ctx context.Context, q dbtx.Querier) error {
		if err := s.orders.ExcludeDriverTx(ctx, q, orderID, uid); err != nil {
			return err
		}
		return s.auditTx(ctx, q, r, "driver.order_released", "order", orderID, map[string]any{
			"reason": reason, "note": note, "status": status,
		})
	}
	if _, err := s.orders.TransitionAudited(ctx, uid, []string{"driver"},
		orderID, orders.StDispatching, note, hook); err != nil {
		// **والدوامُ يعود إن لم يقع الترك** — لا يُغلَق دوامُ من بقي الطلبُ معه.
		if rerr := shifts.Reopen(ctx, s.pg, uid, closedShift); rerr != nil {
			s.logger.Error("الترك: تعذّر إرجاعُ الدوام", "driver", uid, "error", rerr)
		}
		s.respondErr(w, err)
		return
	}
	// **والمحرّكُ يُصفّي السائقَ بنفسه** (`driver_id = NULL` في الانتقال إلى
	// الطابور). **وهذا احتياطٌ مشروطٌ بأنّه ما زال له.**
	if _, err := s.pg.Exec(ctx,
		`UPDATE orders SET driver_id = NULL WHERE id = $1 AND driver_id = $2`,
		orderID, uid); err != nil {
		s.respondErr(w, err)
		return
	}

	// ══════════════════════════════════════════════════════════════════
	// **وغرفةُ الطوارئ تراه** (قراراتُ المالك ٢٠٢٦-١٠-٠٤)
	// ══════════════════════════════════════════════════════════════════
	//
	// **الحادثُ والعطلُ والظرفُ القاهرُ قبل الاستلام صفٌّ في الصندوق** — كان التركُ
	// يحرّر وينبّه ويمضي بلا أثرٍ في الغرفة. **وطلباتُه الأخرى غيرُ المستلَمة تُحرَّر
	// معه** (كما يفعل الطارئُ بعد الاستلام) — دوامُه أُغلق، **ولا يُترك طلبٌ مع من خرج.**
	emergencyID := s.recordReleaseEmergency(ctx, uid, orderID, emergencyKindOf(reason), note)
	others := s.emergencyOtherOrders(ctx, uid, orderID)

	body := "#" + strconv.FormatInt(number, 10) + " — " + releaseReasonLabels[reason] + " · " + note
	for _, o := range others {
		if o.Released {
			body += " · #" + strconv.FormatInt(o.Number, 10) + " حُرّر إلى الطابور"
		} else {
			body += " · #" + strconv.FormatInt(o.Number, 10) + " البضاعةُ معه — لم يُحرَّر، اتّصل به"
		}
	}
	href := "/dashboard/orders"
	if emergencyID != "" {
		href = "/dashboard/emergencies/" + emergencyID
	}
	s.notify.NotifyOps(ctx, notifications.Input{
		Kind: notifications.KindOrder, Title: notifTitles.driverReleased, Body: body,
		Entity: "order", EntityID: orderID, Href: href,
	})
	// **ويُخبَر الزبون** — «طرأ ظرفٌ على السائق، ونرسل لك سائقاً آخر الآن».
	s.notifyCustomerEmergency(ctx, orderID, emergencyCustomerRedispatch)
	for _, o := range others {
		if o.Released {
			s.notifyCustomerEmergency(ctx, o.ID, emergencyCustomerRedispatch)
		}
	}
	s.touch("emergency", "ops")
	s.touch("order", "ops")
	s.touch("driver", "ops")
	httpx.JSON(w, http.StatusOK, map[string]any{"released": true, "shift_ended": true})
}

// releaseReasonLabels **سببُ الترك كما يقرؤه المكتب.**
var releaseReasonLabels = map[string]string{
	"bike_broken":   "تعطّلت الدرّاجة",
	"accident":      "حادث",
	"force_majeure": "ظرفٌ قاهر",
}

var (
	// errReleaseReasonRequired **تركٌ بلا سببٍ من الثلاثة أو بلا كلمة.**
	errReleaseReasonRequired = httpx.NewError(http.StatusBadRequest,
		"release_reason_required", "errors.release_reason_required")
	// errReleaseWrongStage **لا تركَ بعد الاستلام** — بابُه الطارئ.
	errReleaseWrongStage = httpx.NewError(http.StatusConflict,
		"release_wrong_stage", "errors.release_wrong_stage")
	// errDriverExcluded **ترك هذا الطلبَ من قبل — لا يعود إليه.**
	errDriverExcluded = httpx.NewError(http.StatusConflict,
		"driver_excluded", "errors.driver_excluded")
)

// driverOwnsOrder يتحقق أن الطلب مُسنَد لهذا السائق.
func (s *Server) driverOwnsOrder(r *http.Request, orderID string) bool {
	var owns bool
	err := s.pg.QueryRow(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1 AND driver_id = $2)`,
		orderID, userIDFrom(r)).Scan(&owns)
	return err == nil && owns
}

// handleDriverCash كشف صندوقه: ما حصّله وما سلّمه.
func (s *Server) handleDriverCash(w http.ResponseWriter, r *http.Request) {
	// **وصفحةٌ محدودةٌ بعدٍّ** — (قرارُ المالك ٢٠٢٦-٠٨-١٠).
	//
	// **وكشفُ صندوقه دفترُ ذمّةٍ لا قائمةَ عرض**: يُقيَّد فيه كلُّ تحصيلٍ
	// وكلُّ تسليم. **ومئةٌ صامتةٌ تعني أنّ سائقاً يراجع ما عليه فلا يجد
	// نصفَه** — ويحتجّ بما رأى.
	pg := pagingOf(r, 25)
	var count int
	if err := s.pg.QueryRow(r.Context(),
		`SELECT count(*) FROM driver_cash_entries WHERE driver_id = $1`,
		userIDFrom(r)).Scan(&count); err != nil {
		s.respondErr(w, err)
		return
	}
	// ══════════════════════════════════════════════════════════════════
	// **ومِمَّن قبض — باسمه لا بصفته**
	// ══════════════════════════════════════════════════════════════════
	//
	// (تصحيحُ المالك ٢٠٢٦-٠٨-١٣: «مكتوبٌ قبضتُ من زبون، وهذا غلط —
	//  لازم يُذكر اسمُ الزبون، أساساً هو معروف».)
	//
	// **وكشفُ الصندوق دفترُ ذمّةٍ يُراجَع بعد أيّام**: «قبضتُ من زبون»
	// ثلاثَ مرّاتٍ في يومٍ لا تُميّز واحدةً من أخرى، **ومن اختلف على
	// مبلغٍ لا يجد في كشفه ما يشير إلى أحد.**
	//
	// **والاسمُ معروفٌ في الصفّ نفسِه** — الطلبُ موصولٌ بالقيد، وصاحبُه
	// موصولٌ بالطلب. **فقيدٌ يُخفيه يُخفي ما عنده لا ما لا يملك.**
	//
	// **وفارغُه يبقى فارغاً**: قيدٌ بلا طلبٍ (تسويةُ إدارة) لا اسمَ له،
	// **والشاشةُ تقول صفتَه حينئذٍ.**
	rows, err := s.pg.Query(r.Context(), `
		SELECT e.kind, e.amount, e.note, o.number,
		       COALESCE(NULLIF(cu.full_name, ''), '') AS customer_name,
		       e.created_at,
		       CASE WHEN od.id IS NULL THEN NULL ELSE COALESCE(
		           (SELECT string_agg(DISTINCT m.name, ' · ' ORDER BY m.name)
		              FROM order_items oi JOIN merchants m ON m.id = oi.merchant_id
		             WHERE oi.order_id = od.id),
		           (SELECT m.name FROM merchants m
		             WHERE m.id = COALESCE(od.merchant_id, od.partner_merchant_id)),
		           -- **وطلبُ الواتساب باسم متجره المكتوب** (٢٠٢٦-١١-٠٥).
		           NULLIF(od.pickup_name, ''),
		           '') END,
		       od.delivery_fee,
		       od.platform_commission + od.commission_waived,
		       od.commission_waived,
		       od.promo_delivery_waived
		FROM driver_cash_entries e
		LEFT JOIN orders o ON o.id::text = e.ref
		LEFT JOIN users cu ON cu.id = o.customer_id
		-- تفصيل الطلب لسطور التحصيل والمحو وردّ نقد المستلم وحدها — كالكشف بلوحة الإدارة (cashbox.go).
		LEFT JOIN orders od ON e.kind IN ('order_collection', 'commission_waived', 'recipient_cash_returned', 'collection_reversed', 'store_commission_fix', 'driver_fee_kept')
		                   AND od.id::text = e.ref
		WHERE e.driver_id = $1
		ORDER BY e.id DESC LIMIT $2 OFFSET $3`, userIDFrom(r), pg.PerPage, pg.Offset)
	if err != nil {
		s.respondErr(w, err)
		return
	}
	defer rows.Close()

	type entry struct {
		Kind   string `json:"kind"`
		Amount int64  `json:"amount"`
		Note   string `json:"note"`
		// CustomerName **مِمَّن قبض** — وفارغٌ لقيدٍ بلا طلب.
		OrderNumber  *int64    `json:"order_number"`
		CustomerName string    `json:"customer_name"`
		CreatedAt    time.Time `json:"created_at"`
		// تفصيل التحصيل (٢٠٢٦-١٠-٢٧) — التطبيق كان يقرؤه ولا يصله إلا كشف الإدارة.
		// حقول مضافة تغيب عن سطور التسليم والتسوية.
		MerchantName     *string `json:"merchant_name,omitempty"`
		FeePart          *int64  `json:"fee_part,omitempty"`
		CommissionPart   *int64  `json:"commission_part,omitempty"`
		CommissionWaived *int64  `json:"commission_waived,omitempty"`
		FreeWaived       *int64  `json:"free_waived,omitempty"`
	}
	out := []entry{}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.Kind, &e.Amount, &e.Note, &e.OrderNumber,
			&e.CustomerName, &e.CreatedAt, &e.MerchantName, &e.FeePart,
			&e.CommissionPart, &e.CommissionWaived, &e.FreeWaived); err != nil {
			s.respondErr(w, err)
			return
		}
		// **والاسمُ الأوّلُ وحده** (قرارُ المالك ٢٠٢٦-١١-٠٥، البند ٥) — يميّز القيدَ في
		// كشفه (طلبُ ٢٠٢٦-٠٨-١٣) ولا يصير قائمةَ زبائن.
		e.CustomerName = textguard.FirstName(e.CustomerName)
		out = append(out, e)
	}
	httpx.JSON(w, http.StatusOK, paged("entries", out, count, pg))
}

// TodayDrive **مسافةُ طلبات السائق اليوم** — **يومُ شغل المنصّة** (قرار المالك ٢٠٢٦-١١-٠٦): ما
// انتهى من فتح المنصّة لإغلاقها، وصفرٌ بالفتح التالي؛ والمنصّةُ ٢٤ ساعة ⇒ ٩←٩. من `order_drives` لا من الأثر (لا يُقاس هنا مرّةً
// ثانية). قطعٌ انتهت اليوم، **وقطعةٌ مفتوحةٌ ما دام الطلبُ فعلاً بيده** (أو مشوارُ إرجاعه قائم) —
// فصفٌّ بقي «لسّا معه» بلا سبب لا يُضاف لكلّ يومٍ للأبد. وطلبٌ له قطعتان يُعدّ مرّة.
func (s *Server) TodayDrive(ctx context.Context, driverID string, now time.Time) (int, int, error) {
	day, err := drivermonitor.AccountDay(ctx, s.pg, now)
	if err != nil {
		return 0, 0, err
	}
	wd, err := s.driverWorkDay(ctx, day)
	if err != nil {
		return 0, 0, err
	}
	var m, n int
	err = s.pg.QueryRow(ctx, `
		SELECT COALESCE(sum(d.to_pickup_m + d.with_order_m), 0)::int, count(DISTINCT d.order_id)::int
		  FROM order_drives d
		 WHERE d.driver_id = $1
		   AND CASE WHEN d.ended_at IS NOT NULL
		            THEN d.ended_at >= $2 AND d.ended_at < $3
		            WHEN $4 >= $3 THEN false
		            ELSE EXISTS (SELECT 1 FROM orders o
		                          WHERE o.id = d.order_id AND o.driver_id = d.driver_id
		                            AND (o.closed_at IS NULL
		                                 OR (o.return_to IS NOT NULL AND o.goods_handed_at IS NULL)))
		       END`, driverID, wd.From, wd.End, now).Scan(&m, &n)
	return m, n, err
}
