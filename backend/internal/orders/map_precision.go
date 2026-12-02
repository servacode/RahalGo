package orders

// ══════════════════════════════════════════════════════════════════════
// **دقّةُ الخريطة** (قرارُ المالك ٢٠٢٦-١٢-٠٢، هجرة ٠٥٧٦)
// ══════════════════════════════════════════════════════════════════════
//
// ثلاثةُ أشياء:
//
//  1. **نقطةُ الوقوف المتعلَّمة**: عند صورة التسليم يُسجَّل أين وقف الكابتنُ فعلاً (إن كانت الدقّةُ ≤
//     `orders.stop_point_max_accuracy_m`). حين تتجمّع نقطتان أو أكثر لنفس العنوان على ٣٠ م من بعضها
//     تصير بابَ العنوان (`order_door` في القاعدة) — وتُخدَم بحقلَي المدخل `entrance_lat/lng` نفسيهما.
//
//  2. **أولويةُ الوجهة** (الأعلى يغلب):
//     المدخلُ المحفوظ (`saved`) > النقطةُ المتعلَّمة (`learned`) > موقعُ الزبون المباشر الدقيق إن بعُد عن
//     «الباب المعروف» أكثرَ من `orders.live_location_switch_m` > دبّوسُ العنوان.
//     **فالباب المعروف (محفوظٌ أو متعلَّم) هو مرجعُ القياس** لتحويل الطريق إلى الزبون: زبونٌ واقفٌ عند الباب
//     المعروف لا يسحب الطريقَ عنه، وزبونٌ بعيدٌ عنه يسحبه. وحقلُ `pin_gap_m` في الموقع المباشر صار
//     يعني البعد عن هذا الباب (وعن الدبّوس حين لا بابَ معروف) — **فيبقى حكمُ التطبيق القديم
//     (`precise && pin_gap_m > switch_m`) هو حكمَ الخادم نفسَه.**
//
//  3. **جودةُ الدبّوس** (`PinQuality`): درجةٌ من ١٠٠ تُحسب عند القراءة، **ودون `orders.doubtful_pin_score`
//     فهو «مشكوكٌ فيه»**. العواملُ المتاحةُ رخيصاً فقط؛ **ما لم يُنفَّذ**: بُعدُ الدبّوس عن أقرب شارعٍ
//     معروف، و«حُرِّك بيد الزبون» (لا يُحفظ مصدرُ الدبّوس في الطلب).

import (
	"context"
	"strings"
)

// إعداداتُ دقّة الخريطة.
const (
	SettingStopPointMaxAccuracyM = "orders.stop_point_max_accuracy_m"
	SettingDoubtfulPinScore      = "orders.doubtful_pin_score"
	SettingLastMetersPanelM      = "orders.last_meters_panel_m"
)

// أسبابُ شكّ الدبّوس (رموزٌ تترجمها الواجهات).
const (
	PinReasonWhatsApp       = "whatsapp"
	PinReasonNoSavedAddress = "no_saved_address"
	PinReasonDriverSuggest  = "driver_suggested_fix"
	PinReasonLiveGap        = "live_gap"
	PinReasonDoorGap        = "door_gap"
)

// مصدرُ الباب المعروف.
const (
	DoorSaved   = "saved"
	DoorLearned = "learned"
)

// landmarkMaxM **أبعدُ معلمٍ يُذكر للكابتن** — أبعدُ منه لا يدلّ على شيء.
const landmarkMaxM = 500.0

// MapPrecision **ما يُلحَق بالطلب لدقّة الخريطة** — للكابتن المُسنَد والمكتب وحدَهما
// (`privacy_contract.go`)، ويُلحَق في الردّ كـ`customer_live` ولا يُقرأ من استعلام الطلب.
type MapPrecision struct {
	// DoorSource `saved` · `learned` · فارغ (لا بابَ معروف). DoorLearnedN عددُ نقاط العنقود المتعلَّم.
	DoorSource   string `json:"door_source"`
	DoorLearnedN int    `json:"door_learned_n,omitempty"`
	// DoorM بُعدُ الباب المعروف عن دبّوس الطلب بالمتر (nil: لا باب).
	DoorM *float64 `json:"door_m,omitempty"`
	// LiveGapM بُعدُ موقع الزبون المباشر الحديث عن الدبّوس بالمتر (nil: لا موقعَ حديث)، ودقّتُه.
	LiveGapM      *float64 `json:"live_gap_m,omitempty"`
	LiveAccuracyM *float64 `json:"live_accuracy_m,omitempty"`
	// PinQuality ١٠٠ سليمٌ … ٠ مشكوكٌ جداً. PinDoubtful دون العتبة. PinReasons رموزُ الأسباب.
	PinQuality  int      `json:"pin_quality"`
	PinDoubtful bool     `json:"pin_doubtful"`
	PinReasons  []string `json:"pin_reasons"`
	// Landmark أقربُ معلمٍ معتمدٍ من الباب المعروف (أو الدبّوس)، وبعدُه بالمتر — حتّى ٥٠٠ م.
	LandmarkName string   `json:"landmark_name,omitempty"`
	LandmarkM    *float64 `json:"landmark_m,omitempty"`
	// PanelM **مسافةُ لوحة «آخر الطريق»** — من الإعدادات، فلا يحمل التطبيقُ رقماً ثابتاً.
	PanelM int64 `json:"panel_m"`
}

// PinQualityInput **ما يدخل في درجة الدبّوس** — كلُّه مقروءٌ من القاعدة رخيصاً.
type PinQualityInput struct {
	WhatsApp bool
	// HasSavedAddress أللزبون عنوانٌ محفوظٌ على ٣٠ م من الدبّوس؟ (لا يُحكم به على طلب واتساب/بلا حساب).
	HasSavedAddress bool
	HasCustomer     bool
	// DriverSuggested اقتُرح على الزبون تعديلُ نقطته (`dropoff_suggest`) — أي بعُد الكابتن عنها.
	DriverSuggested bool
	// LiveGapM بُعدُ موقع الزبون المباشر الدقيق عن الدبّوس (nil: لا موقعَ دقيقاً حديثاً).
	LiveGapM *float64
	// DoorM بُعدُ الباب المعروف عن الدبّوس (nil: لا باب).
	DoorM *float64
}

// PinQuality **درجةُ الدبّوس وأسبابُ خصمها** — دالّةٌ نقيّةٌ بلا قاعدة.
//
// الخصوم: واتساب −٢٠ · لزبونٍ مسجّلٍ بلا عنوانٍ محفوظٍ قريب −١٠ · اقتُرح تعديلُه −٢٥ ·
// بُعدُ الموقع المباشر الدقيق ≥٤٠ م −١٥، ≥٧٥ −٣٠، ≥١٥٠ −٤٥ · بُعدُ الباب المعروف عن الدبّوس ≥٥٠ −٢٠،
// ≥١٠٠ −٣٥.
func PinQuality(in PinQualityInput) (int, []string) {
	score := 100
	reasons := []string{}
	if in.WhatsApp {
		score -= 20
		reasons = append(reasons, PinReasonWhatsApp)
	} else if in.HasCustomer && !in.HasSavedAddress {
		score -= 10
		reasons = append(reasons, PinReasonNoSavedAddress)
	}
	if in.DriverSuggested {
		score -= 25
		reasons = append(reasons, PinReasonDriverSuggest)
	}
	if in.LiveGapM != nil {
		switch g := *in.LiveGapM; {
		case g >= 150:
			score -= 45
			reasons = append(reasons, PinReasonLiveGap)
		case g >= 75:
			score -= 30
			reasons = append(reasons, PinReasonLiveGap)
		case g >= 40:
			score -= 15
			reasons = append(reasons, PinReasonLiveGap)
		}
	}
	if in.DoorM != nil {
		switch d := *in.DoorM; {
		case d >= 100:
			score -= 35
			reasons = append(reasons, PinReasonDoorGap)
		case d >= 50:
			score -= 20
			reasons = append(reasons, PinReasonDoorGap)
		}
	}
	if score < 0 {
		score = 0
	}
	return score, reasons
}

// RecordStopPoint **يسجّل أين وقف الكابتنُ عند صورة التسليم** — إن كانت الدقّةُ معروفةً ودون `maxAccuracyM`،
// وللطلب عنوانٌ معروفٌ المفتاح (عنوانٌ محفوظٌ أو هاتف). **لا يُحتسب في التعلّم إلّا بعد أن يصير الطلبُ
// «سُلّم»** (`order_door` يضمّ orders). ويردّ هل سُجِّلت. **مرّةً لكلّ طلب** (آخرُ صورةٍ تغلب).
func (s *Service) RecordStopPoint(ctx context.Context, orderID string, lat, lng, accuracyM float64,
	maxAccuracyM int64) (bool, error) {
	if accuracyM <= 0 || accuracyM > float64(maxAccuracyM) {
		return false, nil
	}
	tag, err := s.db.Exec(ctx, `
		INSERT INTO delivery_stop_points (order_id, stop_key, address_id, pin, point, accuracy_m)
		SELECT o.id, k.key,
		       CASE WHEN k.key LIKE 'a:%' THEN substr(k.key, 3)::uuid END,
		       o.dropoff, ST_SetSRID(ST_MakePoint($3, $2), 4326)::geography, $4
		  FROM orders o
		  CROSS JOIN LATERAL (SELECT stop_key_for(o.customer_id, o.recipient_phone, o.dropoff) AS key) k
		 WHERE o.id = $1::uuid AND o.dropoff IS NOT NULL AND o.dropoff_known AND k.key IS NOT NULL
		ON CONFLICT (order_id) DO UPDATE
		   SET point = EXCLUDED.point, accuracy_m = EXCLUDED.accuracy_m, created_at = now()`,
		orderID, lat, lng, accuracyM)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// MapPrecisionRule **حدّا الحكم من الإعدادات** — يُقرآن مرّةً ويُمرَّران.
type MapPrecisionRule struct {
	DoubtfulScore int64
	PanelM        int64
	// LiveMaxAccuracyM **أسوأُ دقّةٍ يُعتدّ بها موقعُ الزبون** في جودة الدبّوس.
	LiveMaxAccuracyM int64
}

// MapPrecisionFor **دقّةُ الخريطة لطلباتٍ بأعيانها** — للكابتن (`driverID` غيرُ فارغ يشترط أنّ الطلب طلبُه)
// أو للمكتب (فارغ). **وما انتهى طلبُه لا يُردّ.**
func (s *Service) MapPrecisionFor(ctx context.Context, orderIDs []string, driverID string,
	rule MapPrecisionRule) (map[string]*MapPrecision, error) {
	out := map[string]*MapPrecision{}
	if len(orderIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT o.id::text, o.origin, o.customer_id IS NOT NULL, o.dropoff_suggest IS NOT NULL,
		       EXISTS (SELECT 1 FROM user_addresses a
		                WHERE a.user_id = o.customer_id AND ST_DWithin(a.location, o.dropoff, 30)),
		       COALESCE(door.source, ''), COALESCE(door.n, 0),
		       CASE WHEN door.point IS NULL THEN NULL ELSE ST_Distance(door.point, o.dropoff) END,
		       CASE WHEN l.point IS NULL THEN NULL ELSE ST_Distance(l.point, o.dropoff) END,
		       l.accuracy_m::float8,
		       lm.name, lm.dist
		  FROM orders o
		  LEFT JOIN LATERAL order_door(o.customer_id, o.recipient_phone, o.dropoff) door ON true
		  LEFT JOIN order_live_locations l ON l.order_id = o.id
		       AND l.at > now() - make_interval(secs => $3::int)
		  LEFT JOIN LATERAL (
		        SELECT m.name, ST_Distance(m.point, COALESCE(door.point, o.dropoff)) AS dist
		          FROM map_landmarks m
		         ORDER BY m.point <-> COALESCE(door.point, o.dropoff) LIMIT 1
		  ) lm ON o.dropoff IS NOT NULL
		 WHERE o.id = ANY($1::uuid[]) AND o.dropoff IS NOT NULL
		   AND ($2::text = '' OR o.driver_id::text = $2::text)`,
		orderIDs, driverID, int(LiveFreshFor.Seconds()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id, origin, source, lmName         string
			hasCustomer, suggested, hasAddress bool
			n                                  int
			doorM, liveGap, liveAcc, lmM       *float64
			lmNamePtr                          *string
		)
		if err := rows.Scan(&id, &origin, &hasCustomer, &suggested, &hasAddress, &source, &n,
			&doorM, &liveGap, &liveAcc, &lmNamePtr, &lmM); err != nil {
			return nil, err
		}
		if lmNamePtr != nil {
			lmName = strings.TrimSpace(*lmNamePtr)
		}
		in := PinQualityInput{
			WhatsApp: origin == "whatsapp", HasCustomer: hasCustomer, HasSavedAddress: hasAddress,
			DriverSuggested: suggested, DoorM: doorM,
		}
		// **الموقعُ المباشرُ يدخل في الجودة إن كان دقيقاً فقط** — التقريبيُّ لا يشهد على شيء.
		if liveGap != nil && liveAcc != nil && *liveAcc <= float64(rule.LiveMaxAccuracyM) {
			in.LiveGapM = liveGap
		}
		score, reasons := PinQuality(in)
		mp := &MapPrecision{
			DoorSource: source, DoorLearnedN: n, DoorM: doorM, LiveGapM: liveGap, LiveAccuracyM: liveAcc,
			PinQuality: score, PinDoubtful: int64(score) < rule.DoubtfulScore, PinReasons: reasons,
			PanelM: rule.PanelM,
		}
		if lmName != "" && lmM != nil && *lmM <= landmarkMaxM {
			mp.LandmarkName, mp.LandmarkM = lmName, lmM
		}
		if source == "" {
			mp.DoorLearnedN = 0
		}
		out[id] = mp
	}
	return out, rows.Err()
}
