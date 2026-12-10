package orders

// ══════════════════════════════════════════════════════════════════════
// **أجرةُ التوصيل حسب منطقة التغطية** (قرارُ المالك ٢٠٢٦-١٢-٠٦)
// ══════════════════════════════════════════════════════════════════════
//
// «منطقة قريبة ١٥٠ وبعيدة ٢٠٠، والطلب من متجرين ٢٥٠ و٣٠٠». **والمفتاحُ يقرّر**
// (`delivery.zone_fees_enabled`، مطفأٌ افتراضاً): مطفأً لا يتبدّل رقمٌ واحد.
//
//	مشتعلاً ⇐ أجرةُ الطلب الجديد = أجرةُ المنطقة التي فيها نقطةُ التسليم (`delivery_zones.zone_fee`)
//	         والأرخصُ إن غطّتها أكثرُ من منطقة (`ZoneCharge.ZoneFee`)
//	         ومنطقةٌ بلا أجرة (صفر) ⇐ أجرةُ اليوم بمفاتيح نوعها
//	         وبلا نقطة تسليم (أمانةٌ بلا موقع، واتسابٌ قبل الموقع) ⇐ أجرةُ اليوم
//	         وخارجَ المناطق ⇐ يُردّ كما اليوم (`out_of_zone`)
//
// **والأجرةُ أساسٌ لا أكثر**: رسمُ المصدر الإضافيّ يُضاف فوقها كما يُضاف اليوم (`extraSourceFee`)،
// وحصّةُ الكابتن بحصّة نوع الطلب نفسِها (`DriverFeeWithShare`)، والعروضُ والبطاقاتُ تُعفي منها كما
// تُعفي من غيرها. **ولا قيدَ في الدفتر يتبدّل** — الرقمُ وحدَه.
//
// **والطلبُ القائمُ لا يُعاد تسعيرُه** — إلّا طلبَ الواتساب حين يصل موقعُ زبونه (`zone_fee_pending`).
//
// **وأجرةُ طلب الواتساب من موقع الزبون وحدَه** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — لا دبّوسُ الموظّف ولا العنوانُ
// المكتوب: بلا أجرةٍ يكتبها الموظّف ينتظر الطلبُ «مقبولاً» حتّى يصل موقعُه (`wa_location_hold`)، ثمّ
// تُكتب أجرتُه وتُقال له أوّلَ مرّة وينزل للكباتن (`releaseWhatsAppHold`). وكذا موافقةُ طلب البوت.

import (
	"context"
	"errors"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
)

// SettingZoneFeesEnabled **مفتاحُ أجرة المنطقة.**
const SettingZoneFeesEnabled = "delivery.zone_fees_enabled"

// FeeBasisZone **الأجرةُ أجرةُ منطقة التغطية** — في عرض «لدي توصيلة» وطلب الواتساب.
const FeeBasisZone = "zone"

// zoneFeesOn **أمشتعلٌ مفتاحُ أجرة المنطقة؟** — من منفّذ النداء (`XG-46`)، وبلا إعداداتٍ لا.
func (s *Service) zoneFeesOn(ctx context.Context, q dbtx.Querier) bool {
	if s.settings == nil {
		return false
	}
	return s.settings.On(q).GetBool(ctx, SettingZoneFeesEnabled)
}

// zoneFeeOf **أجرةُ المنطقة لهذه النقطة إن وجبت** — المفتاحُ مشتعلٌ وللمنطقة أجرة.
func (s *Service) zoneFeeOf(ctx context.Context, q dbtx.Querier, z ZoneCharge) (int64, bool) {
	if z.ZoneFee <= 0 || !s.zoneFeesOn(ctx, q) {
		return 0, false
	}
	return z.ZoneFee, true
}

// ZoneFeeAt **أجرةُ المنطقة لنقطةٍ** — وخارجَ التغطية أو بلا أجرةٍ أو والمفتاحُ مطفأ: لا.
// **وعطبُ القراءة يُردّ** — لا يُقرأ «لا أجرة» من سؤالٍ سقط.
func (s *Service) ZoneFeeAt(ctx context.Context, q dbtx.Querier, lat, lng float64) (int64, bool, error) {
	if !s.zoneFeesOn(ctx, q) || !ValidPoint(lat, lng) {
		return 0, false, nil
	}
	z, err := s.ZoneAt(ctx, q, lat, lng)
	if errors.Is(err, ErrOutOfZone) || errors.Is(err, ErrCoverageUnavailable) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	fee, ok := s.zoneFeeOf(ctx, q, z)
	return fee, ok, nil
}

// SetZoneFeeNotice **يربط رسالةَ الزبون حين تتبدّل أجرتُه بموقعه** — الواتسابُ في الخادم (`main`).
// `fee` ما يدفعه الزبونُ للتوصيل بعدها.
//
// و`held` **الطلبُ كان ينتظر موقعَ الزبون** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — فالرسالةُ أوّلُ ما يسمعه عن الأجرة.
func (s *Service) SetZoneFeeNotice(f func(ctx context.Context, orderID string, fee int64, held bool)) {
	s.zoneFeeNotice = f
}
