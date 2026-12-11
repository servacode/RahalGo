package orders

// ══════════════════════════════════════════════════════════════════════
// **أجرةُ التوصيل من منطقة التغطية — لكلّ الأنواع ودائماً** (قرارُ المالك ٢٠٢٦-١٢-١١)
// ══════════════════════════════════════════════════════════════════════
//
// «كلّ أجور التوصيل من مكان واحد». كانت أجرةُ المنطقة مفتاحاً مطفأً (٢٠٢٦-١٢-٠٦) ولكلّ نوعٍ أساسٌ
// ومسافةٌ وسقف — **وصارت المصدرَ الوحيد**:
//
//	أجرةُ كلّ توصيلة  = أجرةُ المنطقة التي فيها نقطةُ التسليم (`delivery_zones.zone_fee`)
//	                    والأرخصُ إن غطّتها أكثرُ من منطقة (`ZoneCharge.ZoneFee`)
//	منطقةٌ بلا أجرة   ⇐ الأجرةُ الافتراضيّةُ الواحدة (`delivery.fee`، ١٥٠)
//	بلا نقطة تسليم    ⇐ الافتراضيّةُ مؤقّتةً (أمانةٌ بلا موقع المستلِم) — وطلبُ الواتساب ينتظر موقعَ زبونه
//	خارجَ المناطق     ⇐ يُردّ الطلبُ كما اليوم (`out_of_zone`)
//
// والأنواعُ: الطلبُ العاديّ (`DeliveryAt`) و«لدي توصيلة» (`merchantDeliveryFee`) وطلبُ الواتساب بنموذجه
// وبوته (`whatsAppPricing`، `ApproveWABotOrder`) والمشترياتُ والأمانة (`CreateCustomTx`).
//
// **والأجرةُ أساسٌ لا أكثر**: رسمُ المصدر الإضافيّ يُضاف فوقها (`extraSourceFee`)، وحصّةُ المنصّة
// النسبةُ الواحدة (`platformShare`)، والعروضُ والبطاقاتُ تُعفي منها كما تُعفي من غيرها. **ولا قيدَ
// في الدفتر يتبدّل** — الرقمُ وحدَه. **والأجرةُ اليدويّةُ للمكتب وحدَه** (`fee_manual`).
//
// **والطلبُ القائمُ لا يُعاد تسعيرُه** — إلّا طلبَ الواتساب حين يصل موقعُ زبونه (`zone_fee_pending`).
//
// **وأجرةُ طلب الواتساب من موقع الزبون وحدَه** (قرارُ المالك ٢٠٢٦-١٢-٠٩، ودائماً منذ ٢٠٢٦-١٢-١١) —
// لا دبّوسُ الموظّف ولا العنوانُ المكتوب: بلا أجرةٍ يكتبها الموظّف ينتظر الطلبُ «مقبولاً» حتّى يصل
// موقعُه (`wa_location_hold`)، ثمّ تُكتب أجرتُه وتُقال له أوّلَ مرّة وينزل للكباتن (`releaseWhatsAppHold`).
// وكذا موافقةُ طلب البوت.

import (
	"context"
	"errors"

	"github.com/servacode/rahalgo/backend/internal/dbtx"
	"github.com/servacode/rahalgo/backend/internal/pricing"
)

// SettingDefaultFee **الأجرةُ الافتراضيّة** — لمنطقةٍ بلا أجرة (قرارُ المالك ٢٠٢٦-١٢-١١: ١٥٠).
const SettingDefaultFee = "delivery.fee"

// FeeBasisZone **الأجرةُ أجرةُ منطقة التغطية** — في عرض «لدي توصيلة» وطلب الواتساب.
const FeeBasisZone = "zone"

// ManualFeeMax **أعلى أجرةٍ يكتبها المكتبُ بيده** — سقفُ حقل المال في الإعدادات نفسُه؛ يمنع رقماً خاطئاً.
const ManualFeeMax int64 = 100_000

// DefaultFee **الأجرةُ الافتراضيّةُ الواحدة** — من منفّذ النداء (`XG-46`)، وبلا إعداداتٍ صفر.
func (s *Service) DefaultFee(ctx context.Context, q dbtx.Querier) int64 {
	if s.settings == nil {
		return 0
	}
	return pricing.DeliveryFee(ctx, s.settings.On(q))
}

// zoneFeeOf **أجرةُ التوصيل لمنطقةٍ** — أجرتُها إن كانت لها، وإلّا الافتراضيّة.
func (s *Service) zoneFeeOf(ctx context.Context, q dbtx.Querier, z ZoneCharge) int64 {
	if z.ZoneFee > 0 {
		return z.ZoneFee
	}
	return s.DefaultFee(ctx, q)
}

// ZoneFeeAt **أجرةُ التوصيل لنقطة تسليم** — أجرةُ منطقتها، أو الافتراضيّةُ لمنطقةٍ بلا أجرة أو لنقطةٍ
// خارجَ التغطية (والتغطيةُ تُحرَس في بابها لا هنا). و`ok` كاذبٌ لنقطةٍ غير صالحة وحدَها.
// **وعطبُ القراءة يُردّ** — لا يُقرأ «لا أجرة» من سؤالٍ سقط.
func (s *Service) ZoneFeeAt(ctx context.Context, q dbtx.Querier, lat, lng float64) (int64, bool, error) {
	if !ValidPoint(lat, lng) {
		return 0, false, nil
	}
	z, err := s.ZoneAt(ctx, q, lat, lng)
	if errors.Is(err, ErrOutOfZone) || errors.Is(err, ErrCoverageUnavailable) {
		return s.DefaultFee(ctx, q), true, nil
	}
	if err != nil {
		return 0, false, err
	}
	return s.zoneFeeOf(ctx, q, z), true, nil
}

// SetZoneFeeNotice **يربط رسالةَ الزبون حين تتبدّل أجرتُه بموقعه** — الواتسابُ في الخادم (`main`).
// `fee` ما يدفعه الزبونُ للتوصيل بعدها.
//
// و`held` **الطلبُ كان ينتظر موقعَ الزبون** (قرارُ المالك ٢٠٢٦-١٢-٠٩) — فالرسالةُ أوّلُ ما يسمعه عن الأجرة.
func (s *Service) SetZoneFeeNotice(f func(ctx context.Context, orderID string, fee int64, held bool)) {
	s.zoneFeeNotice = f
}
