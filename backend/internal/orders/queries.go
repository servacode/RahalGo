package orders

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/servacode/rahalgo/backend/internal/pricing"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/servacode/rahalgo/backend/internal/dbtx"

	"github.com/jackc/pgx/v5"

	"github.com/servacode/rahalgo/backend/internal/httpx"
	"github.com/servacode/rahalgo/backend/internal/media"
)

const orderSelect = `
	SELECT o.id, o.number,
	       -- **والتوصيلةُ بلا زبون** («لدي توصيلة» · قرارُ المالك ٤): المستلِمُ
	       -- ليس مستخدماً، **فاسمُه ورقمُه في موضع الزبون** — فيراه السائقُ
	       -- والمكتبُ حيث اعتادا بلا شاشةٍ جديدة.
	       COALESCE(o.customer_id::text, ''),
	       COALESCE(cu.phone, o.recipient_phone, ''),
	       COALESCE(cu.full_name, o.recipient_name, ''),
	       -- **ونوعُ الطلب** — الشاشاتُ تعرض به، والخارطةُ تختلف عليه.
	       o.kind, COALESCE(o.custom_request, ''),
	       o.custom_agreed_at, o.custom_goods_amount, o.custom_fee,
	       -- **ثمنُ البضاعة بالدولار ولقطتُه** (قرارُ المالك ٢٠٢٦-١١-٠٩).
	       o.custom_goods_usd, o.goods_fx_rate::float8, o.goods_usd_syp,
	       -- **عرضُ السعر وتأكيدُه** (Batch 2a) — النسخةُ ولحظةُ التأكيد ومبلغُه ونسختُه.
	       o.quote_version, o.quote_confirmed_at, o.quote_confirmed_total, o.quote_confirmed_version,
	       o.quote_rejected_at,
	       -- **الحجزُ ولقطةُ سياسة الأجرة** (Batch 2b/2c).
	       o.custom_reserved_amount, o.custom_fee_source, o.custom_fee_snapshot, o.custom_driver_may_change_fee,
	       o.custom_mode, o.custom_goods_pending, COALESCE(o.driver_fee, 0),
	       -- **وفراغٌ لا NULL** — (الطلبُ الخاصّ ٢٠٢٦-٠٨-٠٩): الحقلان نصّان
	       -- في البنية، **وNULL فيهما يُسقط المسحَ كلَّه** لا هذا الحقلَ وحدَه.
	       -- **وطلبُ الواتساب بلا متجرٍ مربوط** (قرارُ المالك ٢٠٢٦-١١-٠٥) — اسمُ المتجر ورقمُه
	       -- منسوخان على الطلب (pickup_name و pickup_phone)، فتقرؤهما كلُّ شاشةٍ حيث اعتادت.
	       COALESCE(o.merchant_id::text, ''), COALESCE(mr.name, o.pickup_name, ''),
	       COALESCE(NULLIF(mo.phone::text, ''), o.pickup_phone, ''),
	       -- **والمتجرُ التابعُ في المشتريات** (قرارُ المالك ٢٠٢٦-١٠-١٥) — ونسبتُه وما دُفع له.
	       COALESCE(o.partner_merchant_id::text, ''), COALESCE(ptn.name, ''),
	       o.partner_commission_percent, o.custom_store_paid,
	       -- **«من متجر غير تابع لنا»** (قرارُ المالك ٢٠٢٦-١٠-٢٩) — المتجرُ الذي كان منه ومتى ولماذا.
	       COALESCE(ext.name, ''), o.ext_store_at, COALESCE(o.ext_store_reason, ''),
	       o.driver_id, dr.phone, NULLIF(dr.full_name, ''),
	       o.status, o.address_text,
	       ST_Y(o.dropoff::geometry), ST_X(o.dropoff::geometry),
	       o.zone_id, z.name,
	       o.payment_method, o.wallet_scope, o.pay_shamcash, o.subtotal, o.delivery_fee, o.promo_delivery_waived, o.discount, o.prize_discount, o.total,
	       -- **إكراميةُ الكابتن** (٠٥٥٩) — وحصّتُه: المقيّدةُ إن انقيّدت، وإلّا المتوقّعةُ باللقطة.
	       o.tip_amount, o.tip_amount - CASE WHEN o.tip_paid_at IS NOT NULL THEN o.tip_platform_cut
	                                        ELSE o.tip_amount * o.tip_platform_percent / 100 END,
	       o.wallet_paid, o.cash_due, o.promo_code, o.notes, o.cancel_reason, o.created_at,
	       o.sent_to_merchant_at, o.dispatched_at,
	       -- **ومن عُرض عليه ولم يقبل بعد** — يُعرض ما دام العرضُ حيّاً.
	       CASE WHEN o.offer_expires_at > now() THEN od.full_name END,
	       pm.path, o.pod_taken_at,
	       -- **المسافةُ تُقاس ساعةَ السؤال من نقطتين محفوظتين.**
	       COALESCE(ST_Distance(o.pod_at, o.dropoff), -1),
	       o.pod_skip_reason, o.pod_mocked,
	       COALESCE(o.ended_by,''), COALESCE(o.fault,''), COALESCE(o.fail_reason,''),
	       o.returned_at, o.goods_settled_to,
	       -- **وزمنا الطريق كما قالتهما الخريطةُ في لحظتيهما** — ومنهما
	       -- تُقاس مهلةُ الخطّين، **ولا يُقاسان من خطٍّ مستقيمٍ يقصّر
	       -- الطريقَ نصفَه فيتّهم سائقاً سار صحيحا.**
	       o.to_store_eta_sec, o.to_door_eta_sec,
	       -- **طولُ المشوار وبُعدُ السائق** — جوابُ «لماذا تأخّر» و«لماذا هو».
	       -- وسالبٌ يعني «لا يُعرف»: **الجهلُ ليس قرباً.**
	       -- **ونقطةُ الاستلام تشمل المتجرَ التابعَ في المشتريات** (المالك ٢٠٢٦-١٠-٢٥).
	       COALESCE(ST_Distance(COALESCE(o.pickup_override, mr.location, ptn.location), o.dropoff), -1),
	       COALESCE(ST_Distance(
	           (SELECT du.last_location FROM users du
	            WHERE du.id = o.driver_id
	              AND du.last_location_at > now() - interval '15 minutes'),
	           COALESCE(o.pickup_override, mr.location, ptn.location)), -1),
	       -- **والنقطتان خاماً** — للمسافة على الطريق في اللوحة (٢٠٢٦-١٠-٢٥).
	       ST_Y(COALESCE(o.pickup_override, mr.location, ptn.location)::geometry),
	       ST_X(COALESCE(o.pickup_override, mr.location, ptn.location)::geometry),
	       (SELECT ST_Y(du.last_location::geometry) FROM users du WHERE du.id = o.driver_id
	          AND du.last_location_at > now() - interval '15 minutes'),
	       (SELECT ST_X(du.last_location::geometry) FROM users du WHERE du.id = o.driver_id
	          AND du.last_location_at > now() - interval '15 minutes'),
	       -- **وبُعدُ السائق عن الزبون** — بعد الاستلام، أو حين لا نقطةَ استلامٍ معروفة (الخاصّ).
	       COALESCE(ST_Distance(
	           (SELECT du.last_location FROM users du
	            WHERE du.id = o.driver_id
	              AND du.last_location_at > now() - interval '15 minutes'),
	           o.dropoff), -1),
	       -- **أيستردّ كلُّ مصدرٍ في هذا الطلب؟** — bool_and لا bool_or:
	       -- الزرُّ يسترجع من الجميع، **ومن لا يستردّ لا يُسترجع منه.**
	       -- **وبضاعةٌ من متجرين فأكثر لا تعود لمتجر** (قرارُ المالك ٤أ) — للمكتب كلُّها.
	       (SELECT count(DISTINCT COALESCE(oi.merchant_id, o.merchant_id)) FROM order_items oi
	         WHERE oi.order_id = o.id) <= 1 AND
	       COALESCE((SELECT bool_and(m2.accepts_returns) FROM merchants m2
	                 WHERE m2.id IN (SELECT COALESCE(oi.merchant_id, o.merchant_id)
	                                 FROM order_items oi WHERE oi.order_id = o.id
	                                 UNION SELECT o.merchant_id)), mr.accepts_returns,
	                -- **والطلبُ الخاصُّ لا متجرَ له فلا استرجاع** — (٢٠٢٦-٠٨-٠٩).
	                --
	                -- **وكانت الطبقةُ الأخيرةُ تنتهي إلى عمود المتجر وهو NULL
	                -- بلا متجر** — فيسقط مسحُ الصفّ كلِّه لا هذا الحقلَ وحدَه.
	                false),
	       o.prep_minutes, o.ready_at, o.accepted_at, o.picked_up_at, o.delivered_at,
	       -- **ومتى أُقفل** — يُكتب في القاعدة عند كلّ نهاية ولم يكن يُقرأ.
	       -- (انظر Order.ClosedAt.)
	       o.closed_at,
	       lm.thumb_path,
	       -- ملخّص الأصناف في القائمة نفسها: «ماذا طلبتُ؟» أول سؤال يسأله صاحب
	       -- الطلب، وكان يلزمه فتح الطلب ليعرف. العدد بالكمّيات لا بالأسطر
	       -- (صنفان من الشيء نفسه سطرٌ واحد وقطعتان)، والمعاينة أول ثلاثة أسماء.
	       COALESCE((SELECT sum(oi.qty) FROM order_items oi WHERE oi.order_id = o.id), 0),
	       COALESCE((SELECT string_agg(x.name, '، ' ORDER BY x.rn)
	                 FROM (SELECT oi.name, row_number() OVER (ORDER BY oi.name) AS rn
	                       FROM order_items oi WHERE oi.order_id = o.id LIMIT 3) x), ''),
	       -- **الأصناف كاملةً في القائمة نفسها.**
	       --
	       -- كانت المعاينةُ ثلاثةَ أسماء بلا كمّيات ولا خيارات، فتُضطر غرفةُ
	       -- العمليات إلى فتح كل طلبٍ لترى ما فيه — وهي تنظر إلى عشرين طلباً
	       -- في الساعة. وجلبُها بنداءٍ لكل بطاقة يعني عشرين نداءً لصفحةٍ واحدة،
	       -- فتُجمَع هنا في استعلامٍ واحد.
	       COALESCE((SELECT json_agg(json_build_object(
	                          'id', oi.id, 'menu_item_id', oi.menu_item_id,
	                          'name', oi.name, 'unit_price', oi.unit_price,
	                          'qty', oi.qty, 'note', oi.note,
	                          'options', COALESCE(oi.options, '[]'::jsonb),
	                          'drink_for', oi.drink_for, 'drink_option_id', oi.drink_option_id,
	                          'returned', oi.returned,
	                          'image_url', CASE WHEN lim.path IS NULL OR lim.path = '' THEN NULL
	                                            ELSE '/media/' || lim.path END,
	                          'image_thumb_url', CASE WHEN lim.thumb_path IS NULL OR lim.thumb_path = '' THEN NULL
	                                                  ELSE '/media/' || lim.thumb_path END)
	                        -- **والمشروبُ بعد صنفه** — وترتيبُ غيره كما كان.
	                        ORDER BY COALESCE(oi.drink_for, oi.id), oi.drink_for IS NOT NULL, oi.id)
	                 FROM order_items oi LEFT JOIN media lim ON lim.id = oi.image_media_id
	                 WHERE oi.order_id = o.id), '[]'::json),
	       -- **ووصفُ الغرض ومن يدفع** — للتوصيلة وحدَها، وفراغٌ لغيرها.
	       COALESCE(o.parcel_note, ''), COALESCE(o.fee_payer, ''), o.dropoff_known,
	       -- **وأين البضاعةُ إن لم تكن في المتجر** — كلمةُ الطارئ للسائق التالي.
	       COALESCE(o.pickup_override_note, ''),
	       -- **ومشوارُ إرجاع البضاعة** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — وجهتُه ومتى سُلّمت.
	       o.return_to, o.goods_handed_at,
	       -- **وآخرُ ظهورٍ للسائق** — متى وصل آخرُ موضعٍ منه (للمكتب وحدَه).
	       dr.last_location_at,
	       -- **ووضعُ التوصيلة والمبلغُ الذي يُقبض من المستلِم** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
	       -- للتوصيلة وحدَها، وفراغٌ لغيرها.
	       CASE WHEN o.kind = 'merchant_delivery' THEN o.delivery_mode ELSE '' END,
	       o.collect_amount,
	       -- **ومبلغُ الإحضار الحقيقيُّ وموافقةُ المتجر** (قرارُ المالك ٢٠٢٦-١٠-١٦).
	       o.fetch_amount, o.fetch_amount_version, COALESCE(o.fetch_amount_status, ''),
	       o.amount_currency,
	       -- **وأقربُ معلمٍ للتسليم** (قرارُ المالك ٢٠٢٦-١٠-٢١) — للسائق وحدَه.
	       COALESCE(o.near_landmark, ''),
	       -- **وطلبُ السائق لموقع الزبون المباشر** (٢٠٢٦-١٠-٢١).
	       o.live_requested_at, o.live_request_count,
	       -- **وبابُ البناية من عنوان الزبون** (٢٠٢٦-١٠-٢١) — والعنوانُ ما نُسخت منه نقطةُ الطلب.
	       ent.lat, ent.lng,
	       ST_Y(o.dropoff_suggest::geometry), ST_X(o.dropoff_suggest::geometry),
	       -- **وصاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
	       COALESCE(o.amanah_holder_name, ''), COALESCE(o.amanah_holder_phone, ''), o.amanah_direction,
	       -- **وعنوانُ المتجر المفصّل** (قرارُ المالك ٢٠٢٦-١١-٠٣) — للمكتب، تحت اسم المتجر على البطاقة.
	       -- **وفي طلب الواتساب العنوانُ المكتوب** (٢٠٢٦-١١-٠٥).
	       COALESCE(NULLIF(mr.address_text, ''), NULLIF(ptn.address_text, ''), o.pickup_address, ''),
	       -- **وأصلُ الطلب ومن كتبه ومتجرُ متاجرنا المنسوخ** (قرارُ المالك ٢٠٢٦-١١-٠٥).
	       o.origin, o.wa_amanah,
	       COALESCE((SELECT NULLIF(cb.full_name, '') FROM users cb WHERE cb.id = o.created_by), ''),
	       COALESCE(o.pickup_merchant_id::text, ''),
	       -- **وعددُ متاجر الطلب** (هجرة ٠٥٠٢) — داخليٌّ لا يُرسَل (Order.Stops).
	       o.stops,
	       -- **وصورُ الطلب الخاصّ** (هجرة ٠٥٤١) — مساراتٌ تصير روابطَ موقَّعةً عند القراءة.
	       COALESCE((SELECT array_agg(cpm.path ORDER BY cp.position)
	                   FROM order_custom_photos cp JOIN media cpm ON cpm.id = cp.media_id
	                  WHERE cp.order_id = o.id), '{}'::text[])
	FROM orders o
	LEFT JOIN LATERAL (
		-- **المدخلُ المحفوظ أوّلاً ثمّ نقطةُ الوقوف المتعلَّمة** (هجرة ٠٥٧٦، قرارُ المالك ٢٠٢٦-١٢-٠٢) —
		-- وتُخدَم بالحقلَين نفسيهما (entrance_lat/lng) فلا يتغيّر عقدُ التطبيق القديم.
		SELECT ST_Y(d.point::geometry) AS lat, ST_X(d.point::geometry) AS lng
		  FROM order_door(o.customer_id, o.recipient_phone, o.dropoff) d
	) ent ON true
	-- **والزبونُ يُضمّ يساراً** — التوصيلةُ لا زبونَ لها (customer_id فارغ).
	-- **وضمٌّ صلبٌ يُسقطها من كلّ قراءة** — وهي علّةُ الخاصِّ مع المتجر بعينها.
	LEFT JOIN users cu ON cu.id = o.customer_id
	-- **والمتجرُ يُضمّ يساراً** — (الطلبُ الخاصّ ٢٠٢٦-٠٨-٠٩): لا متجرَ له.
	--
	-- **وضمٌّ صلبٌ يُسقطه من كلّ قراءة** — لا يُخطئ ولا يُنذر، **إنّما يختفي
	-- الطلبُ كأنّه لم يكن.** (ووقع: أوّلُ طلبٍ خاصٍّ أُنشئ ثمّ ردّ الخادمُ
	-- «غير موجود» — وهو مكتوبٌ في القاعدة.)
	LEFT JOIN merchants mr ON mr.id = o.merchant_id
	-- **وهاتفُ صاحب المتجر للمكتب** (المالك ٢٠٢٦-١١-٠٣: زرُّ اتّصالٍ جنب المتجر على البطاقة).
	LEFT JOIN users mo ON mo.id = mr.owner_user_id
	LEFT JOIN merchants ptn ON ptn.id = o.partner_merchant_id
	LEFT JOIN merchants ext ON ext.id = o.ext_store_merchant_id
	LEFT JOIN media lm ON lm.id = mr.logo_media_id
	LEFT JOIN users dr ON dr.id = o.driver_id
	LEFT JOIN users od ON od.id = o.offered_driver_id
	LEFT JOIN delivery_zones z ON z.id = o.zone_id
	LEFT JOIN media pm ON pm.id = o.pod_media_id`

func scanOrder(row pgx.Row) (*Order, error) {
	var o Order
	var items []byte
	var pkLat, pkLng, drLat, drLng *float64
	err := row.Scan(&o.ID, &o.Number, &o.CustomerID, &o.CustomerPhone, &o.CustomerName,
		&o.Kind, &o.CustomRequest, &o.CustomAgreedAt, &o.CustomGoodsAmount, &o.CustomFee,
		&o.CustomGoodsUSD, &o.GoodsFXRate, &o.GoodsUSDSYP,
		&o.QuoteVersion, &o.QuoteConfirmedAt, &o.QuoteConfirmedTotal, &o.QuoteConfirmedVersion,
		&o.QuoteRejectedAt,
		&o.CustomReservedAmount, &o.CustomFeeSource, &o.CustomFeeSnapshot, &o.CustomDriverMayChangeFee,
		&o.CustomMode, &o.CustomGoodsPending, &o.DriverFee,
		&o.MerchantID, &o.MerchantName, &o.MerchantPhone,
		&o.PartnerMerchantID, &o.PartnerMerchantName, &o.PartnerCommission, &o.CustomStorePaid,
		&o.ExtStoreMerchantName, &o.ExtStoreAt, &o.ExtStoreReason,
		&o.DriverID, &o.DriverPhone, &o.DriverName,
		&o.Status, &o.AddressText, &o.Lat, &o.Lng, &o.ZoneID, &o.ZoneName,
		&o.PaymentMethod, &o.WalletScope, &o.PayShamcash, &o.Subtotal, &o.DeliveryFee, &o.FreeWaived, &o.Discount, &o.PrizeDiscount, &o.Total,
		&o.Tip, &o.TipDriver,
		&o.WalletPaid, &o.CashDue, &o.PromoCode, &o.Notes, &o.CancelReason, &o.CreatedAt,
		&o.SentToMerchantAt, &o.DispatchedAt, &o.OfferedDriverName,
		&o.ProofURL, &o.ProofTakenAt, &o.ProofMeters, &o.ProofSkipReason, &o.ProofMocked,
		&o.EndedBy, &o.Fault, &o.FailReason, &o.ReturnedAt, &o.GoodsSettledTo,
		&o.ToStoreETASec, &o.ToDoorETASec,
		&o.LegM, &o.DriverToPickupM, &pkLat, &pkLng, &drLat, &drLng, &o.DriverToDropM,
		&o.AcceptsReturns,
		&o.PrepMinutes, &o.ReadyAt, &o.AcceptedAt, &o.PickedUpAt, &o.DeliveredAt, &o.ClosedAt,
		&o.MerchantLogoThumb, &o.ItemsCount, &o.ItemsPreview, &items,
		&o.ParcelNote, &o.FeePayer, &o.DropoffKnown, &o.PickupNote,
		&o.ReturnTo, &o.GoodsHandedAt, &o.DriverSeenAt,
		&o.DeliveryMode, &o.CollectAmount,
		&o.FetchAmount, &o.FetchAmountVersion, &o.FetchAmountStatus,
		&o.AmountCurrency, &o.NearLandmark, &o.LiveRequestedAt, &o.LiveRequestCount,
		&o.EntranceLat, &o.EntranceLng, &o.DropoffSuggestLat, &o.DropoffSuggestLng,
		&o.HolderName, &o.HolderPhone, &o.AmanahDirection, &o.PickupAddress,
		&o.Origin, &o.WAAmanah, &o.CreatedByName, &o.PickupMerchantID, &o.Stops, &o.CustomPhotos)
	if err != nil {
		return nil, err
	}
	// أصنافٌ لا تُفكّ لا تُسقط الطلب: البطاقة تعرض ما بقي وتُخفي القائمة وحدها.
	if pkLat != nil && pkLng != nil {
		o.PickupPt = &[2]float64{*pkLat, *pkLng}
		o.PickupLat, o.PickupLng = pkLat, pkLng
		// **وموقعُ الأمانة لصاحبها** (٢٠٢٦-١٠-٣٠) — لا متجرَ فيها، فنقطةُ الاستلام هي ما حدّده.
		if o.Kind == "custom" && o.CustomMode == CustomModeAmanah {
			o.AmanahPickupLat, o.AmanahPickupLng = pkLat, pkLng
		}
	}
	if drLat != nil && drLng != nil {
		o.DriverPt = &[2]float64{*drLat, *drLng}
	}
	_ = json.Unmarshal(items, &o.Items)
	// **والنسبةُ الصحيحةُ للعرض القديم من الدقيقة** — لا تُقرأ مرّتين.
	o.PartnerCommissionPercent = pricing.RoundedPtr(o.PartnerCommission)
	// بادئة "/media/" تُضاف هنا مرّة واحدة لكل قارئ للطلبات (زبون/متجر/إدارة/سائق)
	// بدل أن يتذكّرها كل معالِج على حدة — ونسيانُها يعني صورةً لا تظهر.
	o.MerchantLogoThumb = media.URLForPtr(o.MerchantLogoThumb)
	// **ومسارُ صورة الإثبات يصير رابطاً** — كسائر الوسائط.
	o.ProofURL = media.SignedURLPtr(o.ProofURL)
	// **وصورُ الطلب الخاصّ روابطُ موقَّعة** (صنفٌ محميّ) — و`[]` لا `null`.
	o.CustomPhotos = SignPhotoPaths(o.CustomPhotos)
	// **وأسُنِد سائق؟** — يُشتقّ هنا **قبل أن تُمحى هويّتُه لبوّابة المتجر**،
	// فيبقى الجوابُ صحيحاً لكلّ قارئ.
	o.DriverAssigned = o.DriverID != nil
	return &o, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (*Order, error) {
	return s.getByID(ctx, s.db, id)
}

// getByID القراءةُ نفسُها **بالمنفّذ المُمرَّر** — `XG-33`.
//
// **وطلبٌ أُنشئ داخلَ معاملةٍ لا يراه المَسبَح** — **فمن قرأه بغيرها
// وجد «غير موجود».**
func (s *Service) getByID(ctx context.Context, db dbtx.Querier, id string) (*Order, error) {
	o, err := scanOrder(db.QueryRow(ctx, orderSelect+` WHERE o.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	// **تقديرُ الطريق من الإعدادات** — كان رقماً مكتوباً في شاشة الزبون.
	o.DeliveryEstimateMin = 15
	if s.settings != nil {
		if v := s.settings.GetInt(ctx, "orders.delivery_estimate_min"); v > 0 {
			o.DeliveryEstimateMin = int(v)
		}
	}

	// **وبنودُ الطلب من منفّذِ نداءه** — `XG-46`: **كان يُمرَّر المنفّذ
	// ثمّ تُقرأ البنودُ من المَسبَح**، **فوصلةٌ ثانيةٌ داخلَ معاملة.**
	rows, err := db.Query(ctx, `
		SELECT oi.id, oi.menu_item_id, oi.name, oi.unit_price, oi.qty, oi.note, oi.options,
		       oi.drink_for::text, oi.drink_option_id::text, oi.returned,
		       lim.path, lim.thumb_path
		FROM order_items oi LEFT JOIN media lim ON lim.id = oi.image_media_id
		WHERE oi.order_id = $1`, id)
	if err != nil {
		return nil, err
	}
	o.Items = []OrderItem{}
	for rows.Next() {
		var it OrderItem
		var opts []byte
		if err := rows.Scan(&it.ID, &it.MenuItemID, &it.Name, &it.UnitPrice, &it.Qty, &it.Note, &opts,
			&it.DrinkFor, &it.DrinkOptionID, &it.Returned, &it.ImageURL, &it.ImageThumbURL); err != nil {
			rows.Close()
			return nil, err
		}
		it.ImageURL = media.URLForPtr(it.ImageURL)
		it.ImageThumbURL = media.URLForPtr(it.ImageThumbURL)
		it.Options = []OptionSnapshot{}
		_ = json.Unmarshal(opts, &it.Options)
		o.Items = append(o.Items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	o.Items = drinksAfterParents(o.Items)
	// **ومتاجرُ الأقسام للطلب من عدّة متاجر وحدَه** — منها تُبثّ إشارةُ كلّ متجر.
	if o.Stops > 1 {
		if o.partStores, err = partStoresOf(ctx, db, id); err != nil {
			return nil, err
		}
		// **وأقسامُه للمكتب والزبون** — كلٌّ بقدره (`parts_payload.go`).
		if err := s.fillPartPayloads(ctx, db, []*Order{o}); err != nil {
			return nil, err
		}
	}

	eRows, err := db.Query(ctx, `
		SELECT from_status, to_status, actor_id, note, created_at
		FROM order_events WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer eRows.Close()
	o.Events = []Event{}
	for eRows.Next() {
		var e Event
		if err := eRows.Scan(&e.FromStatus, &e.ToStatus, &e.ActorID, &e.Note, &e.CreatedAt); err != nil {
			return nil, err
		}
		o.Events = append(o.Events, e)
	}
	if err := eRows.Err(); err != nil {
		return nil, err
	}
	o.Rating = s.ratingFor(ctx, db, id)
	// **وما يدفعه السائقُ للمتاجر عند الاستلام** (٢٠٢٦-١٠-١٥) — من حسبة التسوية نفسِها.
	if err := s.fillPayMerchant(ctx, db, o); err != nil {
		return nil, err
	}
	// **وعمولةُ المتجر التابع** (٢٠٢٦-١٢-٠١) — للعرض، وتعذّرُها لا يُسقط الطلب.
	_ = s.fillStoreCommissionEst(ctx, db, []*Order{o})
	// **ومرحلتُه تُحسب هنا لا في الشاشة** — موضعٌ واحدٌ لثلاثِ شاشات.
	o.SetStage()
	// **وأحداثُه محمّلةٌ فوق** — فلا استعلامَ ثانٍ لأوقاته.
	o.SetStageTimes(o.Events, s.stageLimits(ctx))
	return o, nil
}

type ListFilter struct {
	Status     string
	MerchantID string
	// OwnerID **صاحبُ المتجر** — طلباتُ متاجره كلِّها.
	//
	// (قرارُ المالك ٢٠٢٦-٠٨-١٦: «ابدأ بملفّ صاحب المتجر».)
	//
	// **وكان الملفُّ يعرض ما اشتراه لنفسه ولا يعرض طلباً واحداً وصل
	// متجرَه** — وهو كلُّ عمله. **و`MerchantID` يخاطب متجراً بعينه،
	// والملفُّ يخاطب إنساناً قد يملك أكثرَ من متجر.**
	OwnerID    string
	CustomerID string
	// CustomerVisibleOnly **قائمةُ الزبون نفسِه** — بلا ما مسحه من سجلّه (٢٠٢٦-١٢-٠٧).
	// **ولا يطلبه غيرُ بابَي الزبون**: الإدارةُ والمتجرُ والكابتنُ يرون الطلبَ كما هو.
	CustomerVisibleOnly bool
	DriverID            string
	Query               string // رقم طلب أو هاتف زبون
	OpenOnly            bool   // الطلبات الجارية فقط
	// SalesOnly **طلباتُ السوق وحدَها — بلا «لدي توصيلة»** (الخطوة ١٨).
	//
	// **سجلُّ المتجر جوابُ «ماذا بعتُ اليوم»** — والتوصيلةُ خدمةٌ طلبها لا بيعٌ
	// باعه، **وسطرٌ بمبيعٍ صفرٍ بين طلباته يُربك حسابَه.** ولها قائمتُها.
	SalesOnly bool
	// ClosedOnly المنتهيةُ وحدَها — **سجلٌّ لا شاشةَ متابعة.**
	//
	// يُستعمل حين تدير المنصةُ الطلبات: **المتجرُ لا يملك زرّاً في الجارية**،
	// وشاشةٌ تُشاهَد ولا تُلمَس تُربك أكثرَ ممّا تُفيد. **وسؤالُه الحقيقيّ
	// «ماذا بعتُ اليومَ وبكم؟» — وجوابُه في السجلّ.**
	ClosedOnly bool
	// AwaitingOffice **بلاغُ سائقٍ ينتظر قرارَ المكتب** — بطاقةُ «بانتظار قرارك»
	// في الرئيسيّة تفتح الطلباتِ عليه (قرارُ المالك ٢٠٢٦-١٠-٠٣). **وشرطُه
	// نصُّ العدّ نفسُه** (`awaitingOfficeSQL`).
	AwaitingOffice bool
	// Stage **مرحلةُ الطلب الجاري** (`LiveStages`) — بطاقاتُ «الآن» في رئيسيّة
	// المدير تفتح الطلباتِ عليها (قرارُ المالك ٢٠٢٦-١٠-٠٤). **وشرطُها نصُّ
	// العدّ نفسُه** (`LiveStageSQL`)، ومرحلةٌ لا تُعرف تُردّ لا تُتجاهَل.
	Stage string
	// Board **فلترٌ من فلاتر اللوحة** (`BoardFilterSQL`) — وفارغُه بلا فلتر.
	//
	// (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٣: كلُّ عدّادٍ يُضغط فيفتح القائمةَ
	// **بالشرط الذي عدّه بعينه.**)
	Board string
	// Priority **ترتيبُ اللوحة بالأولويّة** (`PriorityOrderSQL`، البند ١) —
	// وبدونه الأحدثُ أوّلاً كما في السجلّ.
	Priority bool
	// From وTo **مدى تاريخ الإنشاء بيوم دمشق** — `YYYY-MM-DD`، وكلاهما شاملٌ.
	//
	// (قرارُ المالك ٢٠٢٦-١٠-٠٣: سجلُّ الطلبات يُرشَّح بالتاريخ والمتجر والسائق.)
	//
	// **واليومُ يومُ أهله لا يومُ غرينتش** — كما في أرقام الرئيسيّة: بفارق
	// الثلاث ساعات تقع طلباتُ الليل في يومٍ آخر. **وفارغٌ يعني «بلا حدّ».**
	From string
	To   string
	// Kind **نوعُ الطلب** — `standard` · `custom` · `merchant_delivery`، وفارغُه الكلّ.
	//
	// (سجلُّ الطلبات ٢٠٢٦-١٠-٠٤: «لا طريقةَ تجيب الطلباتِ الخاصّة لحالها».)
	Kind string
	// AnySource **المتجرُ مصدرٌ في الطلب لا صاحبُه الأوّلُ وحدَه** — للإدارة.
	//
	// (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٧: الطلبُ متعدّدُ المصادر يظهر تحت كلّ
	// متجرٍ شارك فيه.) **وبوّابةُ المتجر لا تطلبه** — سجلُّه ما باعه هو.
	AnySource bool
	// ForStore **سجلُّ متجرٍ بعينه في بوّابته** — الطلبُ الذي هو متجرُه الأوّل **أو له فيه قسم**
	// (طلبٌ واحدٌ بعدّة محطّات، ٢٠٢٦-١١-٠٥). **وبالأقسام لا بالبنود**: قسمٌ رفضه المتجرُ
	// يبقى في سجلّه ولو خرجت بنودُه. **و«منتهٍ له»** = انتهى الطلبُ **أو** رُفض قسمُه أو أُزيل.
	ForStore bool
	// WithCounts **أعدادُ الحالات بالشرط نفسِه** — تتبع البحثَ والفلاتر.
	WithCounts bool
	// StaffSearch **البحثُ الأعرض للوحة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — باسم السائق وهاتفه،
	// واسم المتجر وهاتفه، وكود الخصم. **وبوّابةُ المتجر والزبون لا تطلبه.**
	StaffSearch bool
	// Pay **طريقةُ الدفع** — `cash` · `wallet`، وفارغُه الكلّ (`payFilters`).
	Pay string
	// Late **سُلّم متأخّراً** (`LateDeliverySQL`) — **ويحتاج المهلَ** (`StuckLimits`).
	Late bool
	// Waived **عمولتُه ممحيّة** («ما استلمت العمولة»).
	Waived  bool
	Page    int
	PerPage int
}

// errDateRangeInverted **«من» بعد «إلى»** — يُردّ ولا يُعرض سجلٌّ فارغٌ صامت.
var errDateRangeInverted = httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")

// listKinds أنواعُ الطلب التي يُرشَّح بها.
//
// و`custom_purchase` و`custom_amanah` **شطرا الطلب الخاصّ** بـ`custom_mode` —
// (قرارُ المالك ٢٠٢٦-١٠-٢٧: «مشتريات» و«أمانة» فلتران منفصلان.) **و`custom`
// باقٍ للروابط القديمة** — يجمع الشطرين كما كان.
//
// **و`whatsapp` طلباتُ الواتساب** (قرارُ المالك ٢٠٢٦-١١-٠٥) — بأصلها لا بنوعها، **و`merchant_delivery`
// صار «توصيلات المتاجر» وحدَها** (أصلُها التطبيق): طلبُ الواتساب لا يُعدّ توصيلةً أرسلها متجر.
var listKinds = map[string]bool{"standard": true, "custom": true, "merchant_delivery": true,
	"custom_purchase": true, "custom_amanah": true, "whatsapp": true}

// customModeKinds **فلترُ الشطر ← قيمةُ `custom_mode`.**
var customModeKinds = map[string]string{"custom_purchase": "purchase", "custom_amanah": "amanah"}

// validUUID **أهو معرّفٌ صالح؟** — فلا يُصبّ نصٌّ فاسدٌ `uuid` فيسقط الاستعلام.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
				return false
			}
		}
	}
	return true
}

// ListWhere **شرطُ القائمة كلُّه إلّا الحال** — نصٌّ واحدٌ للقائمة والعدّ والتصدير.
//
// (سجلُّ الطلبات ٢٠٢٦-١٠-٠٤.) **يُكتب على الأسماء المستعارة `o` و`cu` و`mr`**،
// ومن قرأ به (التصدير) ضمّها بأسمائها — **فالرقمُ في الشاشة هو الرقمُ في الملف.**
//
// # ولا تحويلَ لنصّ
//
// **كانت المقارناتُ `o.merchant_id::text = $2`** — والتحويلُ يُعطّل الفهارس.
// **والشرطُ يُبنى بما طُلب وحدَه**، لا `($2 = ” OR …)` لكلّ فلتر: **الخطّةُ
// تُبنى للمُرشِّح الحاضر.** ومعرّفٌ فاسدٌ لا يطابق شيئاً كما كان.
func ListWhere(f ListFilter, lim StuckLimits) (string, []any, error) {
	if !validDay(f.From) || !validDay(f.To) {
		return "", nil, errBadDateRange
	}
	if f.From != "" && f.To != "" && f.From > f.To {
		return "", nil, errDateRangeInverted
	}
	if f.Kind != "" && !listKinds[f.Kind] {
		return "", nil, errBadDateRange
	}
	if f.Pay != "" && payFilters[f.Pay] == "" {
		return "", nil, errBadDateRange
	}
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	var b strings.Builder
	// storeArg **معاملُ المتجر في سجلّه** (`ForStore`) — وفارغُه لغيره.
	storeArg := ""
	b.WriteString(` WHERE TRUE`)
	and := func(cond string) {
		b.WriteString("\n\t\tAND ")
		b.WriteString(cond)
	}
	byID := func(col, id string) {
		if !validUUID(id) {
			and(`FALSE`)
			return
		}
		and(col + ` = ` + arg(id) + `::uuid`)
	}
	if f.MerchantID != "" {
		if f.AnySource && validUUID(f.MerchantID) {
			// **وأيُّ متجرٍ شارك** (البند ٧) — صاحبُ الطلب أو مصدرُ صنفٍ فيه **أو له قسم**
			// (طلبٌ بعدّة محطّات: قسمٌ رُفض خرجت بنودُه وبقي قسمُه).
			p := arg(f.MerchantID)
			and(`(o.merchant_id = ` + p + `::uuid OR EXISTS (SELECT 1 FROM order_items oi
			     WHERE oi.order_id = o.id AND oi.merchant_id = ` + p + `::uuid)
			     OR EXISTS (SELECT 1 FROM order_parts op
			     WHERE op.order_id = o.id AND op.merchant_id = ` + p + `::uuid))`)
		} else if f.ForStore && validUUID(f.MerchantID) {
			p := arg(f.MerchantID)
			and(StoreOrdersSQL(p))
			storeArg = p
		} else {
			byID(`o.merchant_id`, f.MerchantID)
		}
	}
	if f.CustomerID != "" {
		byID(`o.customer_id`, f.CustomerID)
	}
	if f.CustomerVisibleOnly {
		and(`o.customer_hidden_at IS NULL`)
	}
	if f.DriverID != "" {
		byID(`o.driver_id`, f.DriverID)
	}
	// **وصاحبُ المتجر يجمع متاجرَه كلَّها** — (٢٠٢٦-٠٨-١٦). **والضمُّ يساريٌّ**
	// فلا يُسقط الطلبَ الخاصَّ حين لا يُطلب هذا الشرط.
	if f.OwnerID != "" {
		byID(`mr.owner_user_id`, f.OwnerID)
	}
	if t := NormalizeSearch(f.Query); t != (SearchTerms{}) {
		var or []string
		if t.Number > 0 {
			or = append(or, `o.number = `+arg(t.Number))
		}
		if t.Phone != "" {
			p := arg(EscapeLike(t.Phone))
			or = append(or, `COALESCE(cu.phone::text, o.recipient_phone, '') LIKE '%' || `+
				p+` || '%' ESCAPE '\'`)
			if f.StaffSearch {
				or = append(or, staffSearchPhone(p))
			}
		}
		if t.Name != "" {
			p := arg(t.Name)
			or = append(or, `COALESCE(cu.full_name, o.recipient_name, '') ILIKE '%' || `+
				p+` || '%' ESCAPE '\'`)
			if f.StaffSearch {
				or = append(or, staffSearchName(p))
			}
		}
		and(`(` + strings.Join(or, ` OR `) + `)`)
	}
	// **و«منتهٍ» لسجلّ المتجر يشمل قسمَه المرفوضَ أو المُزال** — والطلبُ ماضٍ بغيره.
	if f.OpenOnly {
		if storeArg != "" {
			and(`(o.closed_at IS NULL AND NOT ` + partClosedSQL(storeArg) + `)`)
		} else {
			and(`o.closed_at IS NULL`)
		}
	}
	if f.ClosedOnly {
		if storeArg != "" {
			and(`(o.closed_at IS NOT NULL OR ` + partClosedSQL(storeArg) + `)`)
		} else {
			and(`o.closed_at IS NOT NULL`)
		}
	}
	// **ومدى التاريخ بيوم دمشق** — يومُ إنشاء الطلب (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ١).
	if f.From != "" {
		and(`o.created_at >= account_day_start(` + arg(f.From) + `::date)`)
	}
	if f.To != "" {
		and(`o.created_at < account_day_start(` + arg(f.To) + `::date + 1)`)
	}
	if mode, ok := customModeKinds[f.Kind]; ok {
		and(`o.kind = 'custom' AND o.custom_mode = ` + arg(mode))
	} else if f.Kind == "whatsapp" {
		and(`o.origin = 'whatsapp'`)
	} else if f.Kind == KindMerchantDelivery {
		and(`o.kind = 'merchant_delivery' AND o.origin = 'app'`)
	} else if f.Kind != "" {
		and(`o.kind = ` + arg(f.Kind))
	}
	if f.SalesOnly {
		and(`o.kind <> 'merchant_delivery'`)
	}
	if f.Pay != "" {
		and(payFilters[f.Pay])
	}
	if f.Late {
		and(LateDeliverySQL(lim))
	}
	if f.Waived {
		and(`o.commission_waived > 0`)
	}
	if f.AwaitingOffice {
		and(awaitingOfficeSQL())
	}
	if f.Stage != "" {
		if LiveStageStatuses(f.Stage) == nil {
			return "", nil, errBadDateRange
		}
		and(LiveStageSQL(f.Stage))
	}
	if f.Board != "" {
		cond, ok := BoardFilterSQL(f.Board, lim)
		if !ok {
			return "", nil, errBadBoardFilter
		}
		and(cond)
	}
	return b.String(), args, nil
}

// errBadDateRange **تاريخٌ لا يُقرأ** — يُردّ ولا يُتجاهَل: **مُرشِّحٌ يسقط
// صامتاً يعرض السجلَّ كلَّه ومن طلبه يظنّه مرشَّحاً.**
var errBadDateRange = httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")

// errBadBoardFilter **فلترُ لوحةٍ لا يُعرف** — يُردّ ولا يُتجاهَل، كأخيه أعلاه.
var errBadBoardFilter = httpx.NewError(http.StatusBadRequest, "validation", "errors.validation")

// validDay **أهو يومٌ بصيغة `YYYY-MM-DD`** — والفارغُ صالحٌ (بلا حدّ).
func validDay(d string) bool {
	if d == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", d)
	return err == nil
}

// fillStageTimes يملأ أوقاتَ المراحل لصفحةِ طلباتٍ كاملة.
//
// ══════════════════════════════════════════════════════════════════════
// **واستعلامٌ واحدٌ للصفحة لا استعلامٌ لكلّ صفّ**
// ══════════════════════════════════════════════════════════════════════
//
// **خمسون طلباً في الصفحة**، ونداءُ أحداثِ كلٍّ على حدة **خمسون رحلةً
// إلى القاعدة** لبطاقاتٍ تُعرض معاً. وهي عائلةُ العطب التي تُسمّى
// «N+1»: **لا تُرى في التطوير حيث الصفّان صفّان**، وتُرى في ذروةٍ فيها
// مئة.
//
// **فمعرّفاتُ الصفحة تُمرَّر دفعةً** (`= ANY`) — رحلةٌ واحدة.
//
// **والترتيبُ بالمعرّف لا بالوقت**: طابعُ الوقت قد يتساوى في حدثين وقعا
// في الثانية نفسِها — **واستلامُ السائق وانطلاقُه يقعان بضغطةٍ واحدة**
// فيتساويان. **والمعرّفُ متسلسلٌ لا يتساوى**، فيحفظ ترتيبَ الوقوع.
func (s *Service) fillStageTimes(ctx context.Context, orders []Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]string, len(orders))
	for i := range orders {
		ids[i] = orders[i].ID
	}
	rows, err := s.db.Query(ctx, `
		SELECT order_id::text, to_status, created_at
		FROM order_events WHERE order_id = ANY($1) ORDER BY id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	byOrder := map[string][]Event{}
	for rows.Next() {
		var id string
		var e Event
		if err := rows.Scan(&id, &e.ToStatus, &e.CreatedAt); err != nil {
			return err
		}
		byOrder[id] = append(byOrder[id], e)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	// **والمهلُ تُقرأ مرّةً للصفحة كلِّها** — قيمةٌ واحدةٌ لخمسين صفّا،
	// **وقراءتُها في الحلقة خمسون نداءً لمخزنٍ لا يتبدّل بينها.**
	lim := s.stageLimits(ctx)
	for i := range orders {
		orders[i].SetStageTimes(byOrder[orders[i].ID], lim)
	}
	return nil
}

// stageLimits المهلُ كما ضبطها المالك من لوحته.
//
// **ولا رقمَ مكتوبٌ هنا** — الافتراضاتُ في فهرس الإعدادات، **وموضعان
// يحملان رقماً واحداً يفترقان يوماً.**
//
// **وبلا مخزنٍ لا حكم**: مهلٌ أصفارٌ تعني «لا علامةَ على أيّ خطّ» —
// **وهو الصمتُ الصحيح** حين لا تُعرف القواعد، لا اتّهامٌ ولا تبرئة.
func (s *Service) stageLimits(ctx context.Context) StageLimits {
	if s.settings == nil {
		return StageLimits{}
	}
	return StageLimits{
		Accept:   int(s.settings.GetInt(ctx, "orders.accept_timeout_min")),
		Prep:     0, // **يُملأ من `prep_minutes` لكلّ طلبٍ على حدة.**
		Driver:   int(s.settings.GetInt(ctx, "orders.driver_timeout_min")),
		Handover: int(s.settings.GetInt(ctx, "orders.handover_timeout_min")),
		// **ومهلتا الطريق تُبنيان لكلّ طلبٍ من خريطته** — وهذا هامشُهما.
		RouteMarginPct: int(s.settings.GetInt(ctx, "orders.route_margin_pct")),
	}
}

func (s *Service) List(ctx context.Context, f ListFilter) (*OrderPage, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 || f.PerPage > 100 {
		f.PerPage = 20
	}
	// **والمهلُ تُقرأ مرّةً للنداء** — للفلتر وللترتيب معاً.
	var lim StuckLimits
	if f.Board != "" || f.Priority || f.Late {
		lim = s.StuckLimitsOf(ctx)
	}
	base, args, err := ListWhere(f, lim)
	if err != nil {
		return nil, err
	}
	// **والحالُ آخرُ الشروط** — فتُعدّ الحالاتُ بالشرط نفسِه بدونه (أسفل).
	where, wargs := base, append([]any{}, args...)
	if f.Status != "" && f.ForStore && validUUID(f.MerchantID) && f.MerchantID != "" && !f.AnySource {
		// **وحالُ الطلب في سجلّ المتجر حالُ قسمه** — قسمٌ رُفض «مرفوض» والطلبُ ماضٍ.
		wargs = append(wargs, f.MerchantID)
		p := `$` + strconv.Itoa(len(wargs))
		wargs = append(wargs, f.Status)
		where += ` AND ` + StoreStatusSQL(p, s.MerchantsSelfManage(ctx)) + ` = $` + strconv.Itoa(len(wargs))
	} else if f.Status != "" {
		wargs = append(wargs, f.Status)
		where += ` AND o.status = $` + strconv.Itoa(len(wargs))
	}
	orderBy := `o.created_at DESC`
	if f.Priority {
		orderBy = PriorityOrderSQL(lim)
	}

	var total int
	if err := s.db.QueryRow(ctx, `
		SELECT count(*) FROM orders o
		LEFT JOIN users cu ON cu.id = o.customer_id
		LEFT JOIN merchants mr ON mr.id = o.merchant_id`+where, wargs...).Scan(&total); err != nil {
		return nil, err
	}

	largs := append(append([]any{}, wargs...), f.PerPage, (f.Page-1)*f.PerPage)
	rows, err := s.db.Query(ctx, orderSelect+where+`
		ORDER BY `+orderBy+` LIMIT $`+strconv.Itoa(len(wargs)+1)+` OFFSET $`+strconv.Itoa(len(wargs)+2),
		largs...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		// **ومرحلتُه معه في القائمة** — البطاقةُ ترسم شريطَها منها،
		// **ولا تطوي الحالاتِ بجدولٍ عندها.**
		o.SetStage()
		orders = append(orders, *o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// **وأقسامُ الطلب بعدّة محطّات** — للمكتب والزبون (`parts_payload.go`)، **وقبل المهل**: مهلةُ
	// الطريق إلى المتجر تزيد بمحطّاته الحيّة (`stopsStageExtra`).
	ptrs := make([]*Order, 0, len(orders))
	for i := range orders {
		ptrs = append(ptrs, &orders[i])
	}
	if err := s.fillPartPayloads(ctx, s.db, ptrs); err != nil {
		return nil, err
	}
	if err := s.fillStageTimes(ctx, orders); err != nil {
		return nil, err
	}

	// **ولا يُحسب أجرُ السائق هنا.**
	//
	// كان يُحسب لكلّ طلبٍ في القائمة — **قراءةُ إعداداتٍ لكلّ صفٍّ لرقمٍ لا
	// يعرضه أحد.** وقد حُذف من بطاقة الطلب (قرارُ المالك ٢٠٢٦-٠٨-٠٤: «لم
	// أطلبها أصلاً»).
	//
	// **وموضعُه دفترُه**: محفظةُ السائق وكشفُ حسابه — حيث يُقرأ مجموعاً.
	page := &OrderPage{Orders: orders, Total: total, Page: f.Page, PerPage: f.PerPage}
	// ══════════════════════════════════════════════════════════════════
	// **والأعدادُ بالشرط نفسِه — بحالٍ فارغ**
	// ══════════════════════════════════════════════════════════════════
	//
	// **ولا شرطَ ثانٍ يُكتب هنا**: نصُّ `where` واحدٌ للقائمة وللعدّ،
	// **ومن أضاف مُرشِّحاً غداً أضافه لهما معاً.** ونصّان يفترقان يوماً
	// **فتقول البطاقةُ اثنين وتعرض القائمةُ ثلاثة** — ولا أحدَ يعرف
	// أيُّهما الصواب.
	//
	// **والحالُ لا يدخل `base`** — يُضاف للقائمة وحدَها، وهو بالضبط ما نريد:
	// **عدٌّ لا يراه ترشيحُ الحال.**
	//
	// **وللمنتهية وحدَها**: شاشةُ العمل لا حالَ منتهيةً فيها،
	// **واستعلامٌ يردّ أصفاراً كلَّها نداءٌ بلا جواب.**
	// **وتتبع البحثَ والفلاترَ دائماً** (سجلُّ الطلبات ٢٠٢٦-١٠-٠٤، البند «البطاقاتُ
	// تتبع البحث»): كانت تُحسب للمنتهية وحدَها **فتقول «الكلّ 179» والقائمةُ فيها
	// طلبٌ واحد** وقت البحث. **و`WithCounts` يطلبها صراحةً.**
	if f.ClosedOnly || f.WithCounts {
		cRows, err := s.db.Query(ctx, `
			SELECT o.status, count(*) FROM orders o
			LEFT JOIN users cu ON cu.id = o.customer_id
			LEFT JOIN merchants mr ON mr.id = o.merchant_id`+base+`
			GROUP BY o.status`, args...)
		if err != nil {
			return nil, err
		}
		defer cRows.Close()
		counts := map[string]int{}
		for cRows.Next() {
			var st string
			var n int
			if err := cRows.Scan(&st, &n); err != nil {
				return nil, err
			}
			counts[st] = n
		}
		if err := cRows.Err(); err != nil {
			return nil, err
		}
		page.Counts = counts
	}
	return page, nil
}

// drinksAfterParents **يضع بندَ المشروب بعد صنفه** — وترتيبُ غيره كما قُرئ.
func drinksAfterParents(items []OrderItem) []OrderItem {
	byParent := map[string][]OrderItem{}
	hasDrinks := false
	for _, it := range items {
		if it.DrinkFor != nil {
			byParent[*it.DrinkFor] = append(byParent[*it.DrinkFor], it)
			hasDrinks = true
		}
	}
	if !hasDrinks {
		return items
	}
	out := make([]OrderItem, 0, len(items))
	for _, it := range items {
		if it.DrinkFor != nil {
			continue
		}
		out = append(out, it)
		out = append(out, byParent[it.ID]...)
		delete(byParent, it.ID)
	}
	// **ومشروبٌ بلا صنفٍ ظاهرٍ لا يُسقط** — يُلحق آخراً.
	for _, it := range items {
		if it.DrinkFor != nil {
			if _, left := byParent[*it.DrinkFor]; left {
				out = append(out, it)
			}
		}
	}
	return out
}
