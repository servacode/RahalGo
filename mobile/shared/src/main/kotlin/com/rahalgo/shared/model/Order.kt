package com.rahalgo.shared.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * ══════════════════════════════════════════════════════════════════════
 * **الطلب كما يراه السائق**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (`driverOrder` في `server/driver_handlers.go` — نفس الأسماء.)
 *
 * # ولا رقم للزبون هنا
 *
 * (قرار المالك ٢٠٢٦-٠٨-٠٩: «لازم الاثنان لا يقدران يوصلان لبعض إلّا عن
 * طريق المنصّة».)
 *
 * **والمحرّك لا يرسله أصلا** — لا يخفيه في الشاشة. **والإخفاء في الشاشة
 * ستارة لا قفل.** والتواصل من قناة الطلب.
 */
@Serializable
data class DriverOrder(
    val id: String = "",
    /** **رقمه المنطوق** — يُقال على الهاتف ويُكتب في الشكوى. */
    val number: Long = 0,
    /**
     * **أمرُ الإدارة عند الباب** — `deliver_now` («سلّم الآن») أو فارغ (٢٠٢٦-١٠-٠٢: «الطلبُ يبقى
     * مع السائق حتّى تحلّ الإدارةُ القصّة»). و«عُد إلى المكتب» تُخرج الطلبَ فتقرؤه نافذةُ الخروج.
     */
    @SerialName("door_instruction") val doorInstruction: String = "",
    @SerialName("door_note") val doorNote: String = "",
    /**
     * **هاتفُ المستلِم في «لدي توصيلة» وحدَها** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — ليس على التطبيق،
     * **فاتّصالٌ وواتساب** بدل الحديث. **وفارغٌ في العاديّ والخاصّ.**
     */
    @SerialName("recipient_phone") val recipientPhone: String = "",
    /**
     * **صاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — كتبهما الزبون، **فاتّصالٌ وواتساب**
     * ليعرف السائقُ أين الأمانة إن لم يشارك صاحبُها موقعَه. للسائق المُسنَد وحدَه، وفارغان لغيرها.
     */
    @SerialName("holder_name") val holderName: String = "",
    /** **«أبعت» أم «أستقبل»** (٢٠٢٦-١١-١٩) — بـ`send`: استلم من الزبون واقبض منه، وسلّم لـ`holderName`. */
    @SerialName("amanah_direction") val amanahDirection: String = "",
    /**
     * **الزبونُ مو بعنوان التوصيل** (قرارُ المالك ٢٠٢٦-١١-٢٤) — جاوب «لا» على «إنت هلق بعنوان التوصيل؟»:
     * **عم يطلب لشخص تاني، فلا موقعَ مباشر** والكابتنُ يمشي عالعنوان المكتوب. وخطأٌ من خادمٍ قديم.
     */
    @SerialName("customer_elsewhere") val customerElsewhere: Boolean = false,
    @SerialName("holder_phone") val holderPhone: String = "",
    /**
     * **أصلُ الطلب** — `app` أو `whatsapp` (قرارُ المالك ٢٠٢٦-١١-٠٥): طلبٌ كتبه المكتبُ من رسالة
     * واتساب، **فتقول البطاقةُ «طلب واتساب»**. وفارغٌ من خادمٍ قديم.
     */
    val origin: String = "",
    /**
     * **«أمانة من شخص» بالواتساب** (قرارُ المالك ٢٠٢٦-١١-١٢) — «استلم الأمانة من» قبل الاستلام
     * و«سلّمها لـ» بعده. وخطأٌ من خادمٍ قديم.
     */
    @SerialName("wa_amanah") val waAmanah: Boolean = false,
    val status: String = "",
    /**
     * **نوعه** — `standard` أو `custom`.
     *
     * **والخاصّ لا سعر له حتّى يتّفقا** (قرار المالك): السائق يدفع من
     * جيبه ويستردّ عند التسليم، **والمنصّة توثّق ولا تحاسب.**
     */
    val kind: String = "standard",

    /**
     * **ما طلبه الزبونُ بلفظه** — وهو كلُّ ما يعرفه السائقُ قبل أن
     * يتّفقا في المحادثة.
     *
     * (تصحيحُ المالك ٢٠٢٦-٠٨-١٣: «الطلبُ الخاصُّ يجب أن يُذكر به ما
     *  نوعُ الطلب — يعني وصفٌ للطلب».)
     *
     * **والمحرّكُ يرسله منذ اليوم الأوّل** (`custom_request`) —
     * **والتطبيقُ لم يكن يقرؤه.** فبطاقةٌ تقول «طلب خاصّ» وحدَها
     * **تطلب من السائق أن يقبل ما لا يعرفه**: أدواءٌ من صيدليّة أم
     * أسمنتٌ من مستودع؟ **والفرقُ بينهما درّاجةٌ ووقت.**
     */
    @SerialName("custom_request") val customRequest: String = "",

    /** **صورُ قائمة الزبون أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١) — روابطُ موقَّعة، وفارغٌ من خادمٍ قديم. */
    @SerialName("custom_photos") val customPhotos: List<String> = emptyList(),

    /**
     * **ما يحمله السائقُ في «لدي توصيلة»** (الخطوة ١٨) — «كيس طعام ساخن، لا
     * يُقلب». **وفي التوصيلة `customer_name` اسمُ المستلِم** — لا حسابَ له.
     */
    @SerialName("parcel_note") val parcelNote: String = "",

    /**
     * **«ملاحظات للسائق» اللي كتبها الزبون** بالعاديّ والخاصّ (قرارُ المالك ٢٠٢٦-١١-٢٠) — كانت
     * تُكتب ولا تصل. بلا رقم تواصل (الخادمُ يشيله)، وفارغةٌ في «لدي توصيلة» ومن خادمٍ قديم.
     */
    @SerialName("customer_note") val customerNote: String = "",

    /**
     * **ملاحظةُ المتجر للسائق في «لدي توصيلة»** (فحصُ جهاز المالك ٢٠٢٦-١٠-٠٣) — «اتّصل قبل
     * الوصول»: كان المتجرُ يكتبها ولا تصل السائق.
     */
    @SerialName("driver_note") val driverNote: String = "",

    /** **من يدفع أجرةَ التوصيلة** — و`merchant_cash`: يقبضها السائقُ من المتجر عند الاستلام. */
    @SerialName("fee_payer") val feePayer: String = "",

    /**
     * **«توصيل» أو «إحضار»** (قرارُ المالك ٢٠٢٦-١٠-١٥) — `send` · `fetch`، وفارغٌ لغير التوصيلة.
     * **وفي الإحضار يقلب الخادمُ الوقفتين**: الاستلامُ من العنوان (`merchant_*`/`nav_*`) والتسليمُ
     * للمتجر (`customer_name`/`lat`/`lng`).
     */
    @SerialName("delivery_mode") val deliveryMode: String = "",

    /**
     * **مبلغٌ يدفعه للمتجر من جيبه ويقبضه من المستلِم** (قرارُ المالك ٢٠٢٦-١٠-١٥) — خارجَ حساب
     * المنصّة وصندوقه. وفراغُه لا شيء.
     */
    @SerialName("collect_amount") val collectAmount: Long? = null,

    /**
     * **«إحضار»: ما كتبه أنّه دفعه بمكان الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٦) — ونسختُه وحالُ
     * موافقة المتجر (`pending` · `approved` · `rejected`، وفارغٌ: لم يُكتب). **ولا «استلمت» قبل
     * الموافقة** إن طلب المتجرُ مبلغاً — والخادمُ يحرسها.
     */
    @SerialName("fetch_amount") val fetchAmount: Long? = null,
    @SerialName("fetch_amount_version") val fetchAmountVersion: Long = 0,
    @SerialName("fetch_amount_status") val fetchAmountStatus: String = "",

    /**
     * **عملةُ المبلغين** (قرارُ المالك ٢٠٢٦-١٠-٢٠) — `SYP` أو `USD`، وفراغُها ليرة.
     * **والدولارُ بالسنتات** (١٢٥٠ = ١٢٫٥٠$) — يُعرض بـ`amountText` لا بـ`money`.
     */
    @SerialName("amount_currency") val amountCurrency: String = "SYP",

    /**
     * **أنقطةُ التسليم معروفة؟** — وفي «لدي توصيلة» بلا نقطةٍ تُكتب نقطةُ المتجر
     * ويُعلَّم هذا **فلا يُوجَّه السائقُ إليها**: يقرأ العنوانَ ويتّصل بالمستلِم.
     */
    @SerialName("dropoff_known") val dropoffKnown: Boolean = true,
    /**
     * **مشوارُ إرجاع البضاعة** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — `office` أو `store`، **وفارغٌ لكلّ
     * طلبٍ سواه.** والطلبُ معه `failed`، **ووجهتُه في `lat`/`lng`/`addressText`**، والزرُّ
     * الوحيدُ «سلّمت البضاعة».
     */
    @SerialName("return_to") val returnTo: String = "",
    /** **اسمُ المتجر في الإرجاع إليه** — وفارغٌ للمكتب. */
    @SerialName("return_label") val returnLabel: String = "",

    /**
     * **ما وُثّق من ثمنٍ وأجرة** — و`null` تعني **«لم يُوثَّق بعد»**.
     *
     * **وهي علامةُ الطور في الطلب الخاصّ**: قبلها يتّفق، **وبعدها
     * يشتري.** (والمحرّك يقولها هكذا في `driver_handlers.go`.)
     *
     * **ولا حالَ ثانيةً في المحرّك تفرّق بينهما** — الحالُ يبقى
     * `assigned` قبل التوثيق وبعده، **والفارقُ طابعُ وقتٍ لا حال.**
     */
    @SerialName("custom_goods_amount") val customGoods: Long? = null,
    /** **ثمنُ البضاعة بالدولار بالسنتات** (٢٠٢٦-١١-٠٩) — غيرُ فارغٍ ⇐ البضاعةُ دولار و`customGoods` صفر. */
    @SerialName("custom_goods_usd") val customGoodsUsd: Long? = null,
    @SerialName("custom_fee") val customFee: Long? = null,

    /**
     * **لقطةُ سياسة الأجرة وعرضُ السعر** (Batch 2c).
     *
     * **من يحدّد الأجرة**: `admin_defined` مع `customDriverMayChangeFee=false`
     * تعني أنّ الأجرةَ مفروضةٌ (قيمتُها في `customFeeSnapshot`) والسائقُ يُدخل
     * البضاعةَ وحدَها؛ ومع `true` تُملأ سلفاً ويجوز تعديلُها؛ و`driver_defined`
     * يُدخل الاثنين. **والمحرّكُ يفرض ذلك** — الشاشةُ تعكسه لا تحرسه.
     *
     * **وحالُ التأكيد**: العرضُ مؤكَّدٌ حين `quoteConfirmedVersion == quoteVersion` —
     * وقبلها لا يبدأ الاستلامُ ويرى السائقُ «بانتظار تأكيد الزبون».
     */
    @SerialName("custom_fee_source") val customFeeSource: String = "driver_defined",
    @SerialName("custom_fee_snapshot") val customFeeSnapshot: Long? = null,
    @SerialName("custom_driver_may_change_fee") val customDriverMayChangeFee: Boolean = true,
    /** **أمانةٌ أم مشتريات** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — `amanah` بلا ثمنِ بضاعة. */
    @SerialName("custom_mode") val customMode: String = "purchase",
    /** **وُثّقت الأجرةُ وثمنُ البضاعة لم يُوثَّق بعد** — خطوةُ المشتريات الثانية. */
    @SerialName("custom_goods_pending") val customGoodsPending: Boolean = false,
    @SerialName("quote_version") val quoteVersion: Long = 0,
    @SerialName("quote_confirmed_version") val quoteConfirmedVersion: Long? = null,
    /** **رفض الزبونُ السعر** (قرارُ المالك ٢٠٢٦-١٠-٢١) — فيعدّله السائقُ ويرسله ثانيةً. */
    @SerialName("quote_rejected_at") val quoteRejectedAt: String? = null,
    /** **يلزم كودُ التسليم من الزبون** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — والكودُ نفسُه لا يصل السائقَ أبداً. */
    @SerialName("delivery_code_required") val deliveryCodeRequired: Boolean = false,

    @SerialName("merchant_name") val merchantName: String = "",
    @SerialName("merchant_phone") val merchantPhone: String? = null,

    @SerialName("address_text") val addressText: String = "",
    @SerialName("customer_name") val customerName: String = "",

    // ── المواضع على الأرض ──
    /** **باب الزبون** — إلزاميّ في المحرّك (`orders.dropoff NOT NULL`). */
    val lat: Double = 0.0,
    val lng: Double = 0.0,
    /**
     * **نقطة الاستلام** — المتجر، أو موضعٌ بديلٌ إن كانت البضاعة ليست فيه.
     *
     * **وتأتي محلولةً من المحرّك** (`nav_lat`): فلا يحسب التطبيق أيّهما
     * الصحيح، **وحسابٌ يقع في مكانين يفترق.**
     *
     * **وفارغة تعني متجراً بلا دبّوس** — ومنذ ٢٠٢٦-٠٨-١٢ لا يُفتح متجر
     * بلا موضع، **لكن القديم منها قد يبقى.**
     */
    @SerialName("nav_lat") val navLat: Double? = null,
    @SerialName("nav_lng") val navLng: Double? = null,
    /** **بابُ البناية** (قرارُ المالك ٢٠٢٦-١٠-٢١) — حفظه سائقٌ سابق، فالتوجيهُ إليه. */
    @SerialName("entrance_lat") val entranceLat: Double? = null,
    @SerialName("entrance_lng") val entranceLng: Double? = null,

    val total: Long = 0,
    /** **ما يقبضه نقدا من الزبون** — وصفر يعني مدفوع سلفا. */
    @SerialName("cash_due") val cashDue: Long = 0,
    /**
     * **شو دفع الزبون من محفظته** (قرارُ المالك ٢٠٢٦-١١-٠٩) — `delivery`: الأجرةُ من المحفظة والبضاعةُ
     * كاش (`cashDue`) · `full` الكل · `none` كاش. **وفارغٌ من خادمٍ قديم.**
     */
    @SerialName("wallet_scope") val walletScope: String = "",
    /** **الزبونُ سيدفع `cashDue` بشام كاش عند الباب.** */
    @SerialName("pay_shamcash") val payShamcash: Boolean = false,
    /** **إكرامية الزبون للكابتن** — حصّتُه، تصله عند التسليم؛ 0 = لا إكرامية. */
    @SerialName("tip_driver") val tipDriver: Long = 0,
    /**
     * **ما يدفعه للمتاجر عند الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٥) — من سلفة المكتب.
     * **وصفرٌ: لا يدفع شيئاً** (المتجرُ «محفظة»، أو الطلبُ ليس عاديّاً).
     */
    @SerialName("pay_merchant") val payMerchant: Long = 0,
    /** **لكلّ متجرٍ ما يدفعه له** — لطلبٍ من مصدرين. */
    @SerialName("pay_merchants") val payMerchants: List<StorePay> = emptyList(),
    /**
     * **«خد من المتجر X»** (خطّةُ المال ٢٠٢٦-١١-١٠): المكتبُ عدّل الطلبَ بعد الاستلام فنقص حقُّ المتجر —
     * الكابتنُ يسترجع الفرقَ من المتجر نفسِه لا من المكتب. **وفارغٌ من خادمٍ قديم.**
     */
    @SerialName("take_from_stores") val takeFromStores: List<StorePay> = emptyList(),
    /** **سؤالُ العمولة قبل «استلمت»** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — وغيابُه: لا سؤال. */
    @SerialName("commission_ask") val commissionAsk: CommissionAsk? = null,
    /** **«صاروا طلبين»** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — وغيابُه: لا زرّ (خادمٌ قديم أو الإعدادُ أطفأه). */
    val split: SplitState? = null,
    /** **«قبض المستحقات»** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — وغيابُه: لا بطاقة (بناءٌ أقدم أو خادمٌ قديم). */
    val handover: Handover? = null,
    /**
     * **المتجرُ التابعُ الذي يشتري منه** في المشتريات (قرارُ المالك ٢٠٢٦-١٠-١٥) — وفارغٌ:
     * يشتري من حيث شاء. وما يدفعه له في `payMerchant` بعد توثيق الثمن (الثمنُ ناقصَ العمولة).
     */
    @SerialName("partner_merchant_name") val partnerMerchantName: String = "",
    @SerialName("items_count") val itemsCount: Int = 0,
    /** **ما يستلمه باسمه وكميّته** (٢٠٢٦-١٠-١٢) — وبأسعار البيع منذ ٢٠٢٦-١٠-٣٠. */
    val items: List<DriverItem> = emptyList(),
    /** **مجموعُ الأصناف وخصمُ الزبون** — لكتلة الفاتورة (٢٠٢٦-١٠-٣٠)، وصفرٌ من خادمٍ قديم. */
    val subtotal: Long = 0,
    val discount: Long = 0,
    /** **ما يكسبه هو** — لا ما يقبضه للمتجر. */
    @SerialName("delivery_fee") val deliveryFee: Long = 0,
    /**
     * **ما أُعفي منه الزبونُ من الأجرة** (توصيلٌ مجّانيّ — قرارُ المالك ٢٠٢٦-١٠-٢٦) — والسائقُ
     * يقبض `deliveryFee` كاملةً. وفوق الصفر تقول البطاقةُ «مجانيّة للزبون · أجرتك كاملة».
     */
    @SerialName("free_waived") val freeWaived: Long = 0,
    /**
     * **عنوان الاستلام كما كُتب** — لا اسم منطقة.
     *
     * (تصحيح المالك ٢٠٢٦-٠٨-١٢.) **والمنطقة وحدة تسعير قد تشمل المدينة
     * كلّها**، فيقرأ السائق «مركز المدينة» في الطرفين ولا يعرف من أين
     * ولا إلى أين.
     *
     * **وهو موضع الاستلام البديل إن وُجد** — البضاعة ليست في المتجر،
     * **ومن قرأ عنوان المتجر ذهب إلى حيث لا شيء.**
     */
    @SerialName("pickup_address") val pickupAddress: String = "",

    /** **كم بينه وبين المتجر بالمتر** — **وسالب يعني «لا يُعرف»**، لا قريب. */
    @SerialName("to_pickup_m") val toPickupM: Double = -1.0,
    /** طول المشوار: من المتجر إلى باب الزبون. */
    @SerialName("leg_m") val legM: Double = -1.0,

    /** متى ينقضي دوره على هذا الطلب — **وفارغ يعني بلا مهلة.** */
    @SerialName("offer_expires_at") val offerExpiresAt: String? = null,
    @SerialName("ready_at") val readyAt: String? = null,
    @SerialName("prep_minutes") val prepMinutes: Int? = null,
    @SerialName("accepted_at") val acceptedAt: String? = null,
    @SerialName("created_at") val createdAt: String = "",
    /**
     * **موقعُ الزبون المباشر إن شاركه** (قرارُ المالك ٢٠٢٦-١٠-١٦) — وفارغٌ: امشِ إلى الدبّوس.
     *
     * **والمحرّكُ لا يرسله شائخاً** — **والتطبيقُ يقيس عمرَه بنفسه بين قراءتين**
     * (`at`)، فنقطةٌ وصلت حديثةً ثمّ سكت صاحبُها لا تبقى وجهةً إلى الأبد.
     */
    @SerialName("customer_live") val customerLive: CustomerLive? = null,
    /** **دقّةُ الخريطة** (٢٠٢٦-١٢-٠٢): الباب المتعلَّم وجودةُ الدبّوس وأقربُ معلم. وغيابُه: لا لوحةَ ولا تحذير. */
    @SerialName("map_precision") val mapPrecision: MapPrecision? = null,
    /**
     * **محطّاتُ الاستلام** (طلبٌ من متجرين فأكثر، ٢٠٢٦-١١-٠٦) — وغائبةٌ في طلب المتجر الواحد، فكلُّ
     * شيءٍ كما كان. **والحقولُ المسطّحةُ أعلاه (`merchantName`/`navLat`…) هي المحطّةُ التالية.**
     */
    val stops: List<PickupStop>? = null,
    /** **المحطّةُ التي يُذهب إليها الآن** (معرّفُ المتجر) — أوّلُ حيّةٍ لم يستلمها هو. */
    @SerialName("next_stop") val nextStop: String? = null,
)

/**
 * **محطّةُ استلامٍ واحدة** (`stops[]` في `driverOrder`) — واسمُ `Stop` محجوزٌ لـ«أحد طلباتي».
 *
 * **`handover`: استلمها سائقٌ سابق** — يذهب إلى نقطة التسليم (`lat`/`lng`) ويأخذ البضاعة منه.
 */
@Serializable
data class PickupStop(
    @SerialName("merchant_id") val merchantId: String = "",
    val seq: Int = 0,
    val name: String = "",
    val phone: String? = null,
    val address: String = "",
    val lat: Double? = null,
    val lng: Double? = null,
    /** `accepted` · `picked_up` · `removed`. */
    val status: String = "accepted",
    val ready: Boolean = false,
    @SerialName("ready_at") val readyAt: String? = null,
    @SerialName("prep_minutes") val prepMinutes: Int? = null,
    @SerialName("arrived_at") val arrivedAt: String? = null,
    @SerialName("picked_up_at") val pickedUpAt: String? = null,
    /** **استلمتُها أنا.** */
    val mine: Boolean = false,
    val handover: Boolean = false,
    val items: List<DriverItem> = emptyList(),
    /** **ما يدفعه نقداً لهذا المتجر عند الاستلام** — وصفرٌ لمتجر المحفظة. */
    @SerialName("pay_amount") val payAmount: Long = 0,
    /** `cash` · `wallet`. */
    @SerialName("pays_by") val paysBy: String = "cash",
)

/**
 * ══════════════════════════════════════════════════════════════════════
 * **آخرُ موقعٍ أرسله الزبون** (`orders.LivePoint` — نفس الأسماء)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **وبُعدُه عن الدبّوس وحدُّ التحويل من المحرّك** — **فلا يحسب التطبيقُ وجهةً
 * غيرَ التي يحسب الخادمُ إليها الطريق.**
 */
@Serializable
data class CustomerLive(
    val lat: Double = 0.0,
    val lng: Double = 0.0,
    @SerialName("accuracy_m") val accuracyM: Double? = null,
    /** **متى وصلت المحرّك** — بتوقيتٍ كامل (`RFC3339`). */
    val at: String = "",
    /** **بُعدُها عن دبّوس العنوان بالمتر** — وسالبٌ: لا يُعرف. */
    @SerialName("pin_gap_m") val pinGapM: Double = -1.0,
    /** **الحدُّ الذي يتحوّل بعده الطريقُ إلى الزبون** — من إعدادات اللوحة. */
    @SerialName("switch_m") val switchM: Long = 50,
    /**
     * **أدقيقةٌ هي؟** (قرارُ المالك ٢٠٢٦-١٠-١٦) — حكمُ المحرّك بدقّتها على حدّ اللوحة
     * (`orders.live_location_max_accuracy_m`). **والتقريبيّةُ تُرى ولا يتحوّل إليها الطريق.**
     *
     * **وغيابُه «لا»** — محرّكٌ لم يقل إنّها دقيقةٌ لا يُصدَّق أنّها عند الباب.
     */
    val precise: Boolean = false,
    /** **آخرُ موقعٍ معروفٍ أقدمُ من دقيقتين** (قرارُ المالك ٢٠٢٦-١٢-٠١) — والعمرُ يُقاس هنا كذلك. */
    val stale: Boolean = false,
)

/**
 * **ما آل إليه طلبٌ كان بيد السائق** (`GET /driver/orders/{id}/outcome`، ٢٠٢٦-١٠-٠٢).
 *
 * **يُسأل حين يختفي طلبٌ من قائمته** — فيُقال له «ألغى الزبونُ الطلب» بدل أن تُغلَق
 * الملاحةُ ويقفز صامتاً. **و`reason` فارغٌ: لا خبر** (سلّمه هو أو أعاده هو).
 */
/** **ما يسلّمه الكابتن وما يبقى معه من هذا الطلب** — `keepsFee`: حصتُه تبقى كاشاً في جيبه (قبضٌ يوميّ). */
@Serializable
data class Handover(
    val cycle: String = "weekly",
    @SerialName("store_commission") val storeCommission: Long = 0,
    @SerialName("delivery_fee") val deliveryFee: Long = 0,
    @SerialName("driver_fee") val driverFee: Long = 0,
    @SerialName("platform_fee_share") val platformFeeShare: Long = 0,
    @SerialName("keeps_fee") val keepsFee: Boolean = false,
)

/** **دورةُ قبض مستحقّات الكابتن** — `daily` · `weekly` · `monthly`، و`available` أبلغ بناؤه الحدَّ؟ */
@Serializable
data class PayoutCycle(
    val cycle: String = "weekly",
    @SerialName("changed_at") val changedAt: String? = null,
    val available: Boolean = false,
    @SerialName("weekly_day") val weeklyDay: Int = 4,
    @SerialName("monthly_day") val monthlyDay: Int = 1,
)

/** **حالُ «صاروا طلبين» على الطلب** — `fee` الزيادةُ المطبّقة (صفر: طلبٌ واحد)، و`pending` طلبٌ ينتظر الإدارة. */
@Serializable
data class SplitState(
    val fee: Long = 0,
    val pending: Boolean = false,
    val manual: Boolean = false,
)

/** **السؤالُ عن عمولة المتجر** — `partner` متجرٌ تابع («نقّصت X؟»)، و`other` غيرُ تابع («أخدت عمولة؟»). */
@Serializable
data class CommissionAsk(
    val kind: String = "",
    @SerialName("merchant_name") val merchantName: String = "",
    /** ما يجب أن ينقص من حقّ المتجر — بعملة `currency` (الدولارُ سنتات). */
    val amount: Long = 0,
    val currency: String = "SYP",
    val max: Long = 0,
)

/** **ما يدفعه السائقُ لمتجرٍ واحدٍ عند الاستلام** (٢٠٢٦-١٠-١٥). */
@Serializable
data class StorePay(
    @SerialName("merchant_id") val merchantId: String = "",
    @SerialName("merchant_name") val merchantName: String = "",
    val amount: Long = 0,
    /** «USD» ⇐ `amount` سنتات. وفارغٌ ليرة (خادمٌ قديمٌ). */
    val currency: String = "",
    /** **ولماذا أقلُّ من الفاتورة** (٢٠٢٦-١١-١٢) — فاتورةُ المتجر وعمولةُ المنصّة ونسبتُها ودَينُه المقتطَع، بعملة `amount`. */
    @SerialName("store_gross") val gross: Long = 0,
    @SerialName("platform_cut") val cut: Long = 0,
    @SerialName("platform_cut_percent") val cutPercent: Double? = null,
    @SerialName("debt_cut") val debtCut: Long = 0,
)

/**
 * **سطرٌ مما يستلمه السائق** — الاسمُ والكميّةُ والخيارات.
 *
 * **ومنذ ٢٠٢٦-١٠-٣٠ بسعر البيع ومشروبه وخياراته بمجموعاتها** (قرارُ المالك: «السائق يشوف
 * الفاتورة كاملة»). **وخادمٌ قديمٌ لا يرسلها**: `unitPrice` فارغٌ فلا مبلغ، و`optionList`
 * فارغةٌ فيُقرأ `options` النصّيّ كما كان.
 */
@Serializable
data class DriverItem(
    val id: String = "",
    val name: String = "",
    val qty: Int = 1,
    val options: String = "",
    @SerialName("unit_price") val unitPrice: Long? = null,
    @SerialName("drink_for") val drinkFor: String? = null,
    @SerialName("option_list") val optionList: List<DriverOption> = emptyList(),
    /** **رجّعه الزبونُ بعد الاستلام** (٢٠٢٦-١١-٠٣) — لا يُقبض ثمنُه. */
    val returned: Boolean = false,
    /** **صورةُ الصنف لحظةَ الطلب** (٢٠٢٦-١١-١٢) — مسارٌ نسبيٌّ من المحرّك، وفارغٌ لطلبٍ قديم. */
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
)

/** **خيارٌ بمجموعته** — «النمرة» و«40». */
@Serializable
data class DriverOption(
    val group: String = "",
    val name: String = "",
)

@Serializable
data class DriverOutcome(
    @SerialName("order_id") val orderId: String = "",
    val number: Long = 0,
    val status: String = "",
    val reason: String = "",
    /** **جملةُ الخادم** — لرمزٍ لا يعرفه التطبيقُ بعد. */
    val message: String = "",
    /** **مشوارُ إرجاعٍ قائم** — `office` أو `store` (قرارُ المالك ٢٠٢٦-١٠-٠٣). */
    @SerialName("return_to") val returnTo: String = "",
)

/**
 * **أسباب التعذّر — مصنّفة لا حرّة.**
 *
 * (`orders/failreasons.go` — ولكلّ سبب ذنب يقرّر التعويض.)
 *
 * **وتُطلب من المحرّك لكلّ حال** (`at_pickup` أو `at_dropoff`): أسباب
 * المتجر لا تصلح عند باب الزبون، **ومن عرضها كلّها** جعله يختار سببا
 * يرفضه المحرّك.
 */
@Serializable
data class FailReasons(val reasons: List<FailReasonItem> = emptyList())

@Serializable
data class FailReasonItem(
    val code: String = "",
    val fault: String = "",
    /**
     * **«fail» يُغلق أو يُسلِّم الطلبَ للعمليات · «report» بلاغٌ لا يمسّه** — الخادمُ يقرّر
     * (زرُّ «لدي مشكلة» لكلّ مرحلةٍ عملُها، ٢٠٢٦-١٠-٠٢). **وافتراضُه «fail»** لخادمٍ قديم.
     */
    val kind: String = "fail",
    /** **أيُنهي الطلب؟** — وما لا يُنهيه (مشكلةُ المتجر) يبقى حيّاً تتابعه العمليات. */
    val closes: Boolean = true,
    /** **بعد كم ثانيةً يُتاح** — انتظارُ الباب خمسَ دقائق، وصفرٌ: متاحٌ الآن. */
    @SerialName("available_in_sec") val availableInSec: Int = 0,
)

/**
 * ══════════════════════════════════════════════════════════════════════
 * **مسارُ الطلب — بالشوارع لا بالهواء**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرار المالك ٢٠٢٦-٠٨-١٢.)
 *
 * **و`available = false` ليست خطأ**: محرّكُ المسارات قد ينام أو لا يجد
 * طريقا، **والشاشة ترسم خطَّها المستقيم كما كانت** ولا تقف.
 *
 * **والنقاط عرضٌ ثمّ طول** — كما تكتبها الشاشة والقاعدة، **والمحرّك
 * يقلبها عن OSRM قبل أن يرسلها** فلا يُقلَب في مكانين.
 */
/**
 * ══════════════════════════════════════════════════════════════════════
 * **بديلٌ واحد — أرقامٌ لا صفات**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (المرحلة ٧، البنود ٥ و٦ و٣٣.)
 *
 * **لا «الأسرع» ولا «الأقصر»** — أمرُ المالك. **بل فرقان بالمتر
 * والثانية، والواجهةُ تصوغهما**: «أقصرُ بـ٤٫٥كم · +١٢د».
 *
 * **وجاهزٌ للملاحة**: `cumulativeM` و`maneuvers` معه في الجلبة نفسِها،
 * **فلا نداءَ ثانٍ عند الاختيار** (البند ٢١).
 */
@Serializable
data class RouteAlternative(
    @SerialName("route_id") val routeId: String = "",
    @SerialName("distance_m") val distanceM: Double = -1.0,
    @SerialName("engine_duration_s") val engineDurationS: Double = -1.0,
    @SerialName("delta_distance_m") val deltaDistanceM: Double = 0.0,
    @SerialName("delta_duration_s") val deltaDurationS: Double = 0.0,
    @SerialName("shared_ratio") val sharedRatio: Double = 0.0,
    /** **موضعُ القرار الأوّل** — إغلاقُ صحّة ٧، وعليه يُبنى التقادم. */
    @SerialName("decision_divergence_m") val decisionDivergenceM: Double = -1.0,
    @SerialName("first_divergence_m") val firstDivergenceM: Double = -1.0,
    val points: List<List<Double>> = emptyList(),
    @SerialName("cumulative_m") val cumulativeM: List<Double> = emptyList(),
    val maneuvers: List<RouteManeuver> = emptyList(),
) {
    /** **صالحٌ للملاحة** — كما في `OrderRoute.hasNavigation`. */
    val hasNavigation: Boolean
        get() = points.size >= 2 &&
            cumulativeM.size == points.size &&
            maneuvers.isNotEmpty()
}

@Serializable
data class OrderRoute(
    val available: Boolean = false,
    @SerialName("distance_m") val distanceM: Double = -1.0,
    @SerialName("duration_s") val durationS: Double = -1.0,
    val points: List<List<Double>> = emptyList(),
    // ══════════════════════════════════════════════════════════════════
    // **وبياناتُ الملاحة — المرحلة ٢**
    // ══════════════════════════════════════════════════════════════════
    //
    // (أمرُ المالك ٢٠٢٦-٠٨-٢٠.)
    //
    // **ولها افتراضاتٌ فارغة**: خادمٌ لم يُحدَّث بعد، أو مسارٌ من
    // مخبأٍ قديم، أو محرّكٌ ردّ بلا خطوات — **والخريطةُ ترسم كما
    // كانت.**
    //
    // **ولا كلمةَ من OSRM هنا**: `kind` مفاهيمُنا، **فيومَ يُبدَّل
    // المحرّكُ لا يُمسّ التطبيق.**
    @SerialName("cumulative_m") val cumulativeM: List<Double> = emptyList(),
    val maneuvers: List<RouteManeuver> = emptyList(),

    // ══════════════════════════════════════════════════════════════════
    // **والبدائلُ — المرحلة ٧، بطلبٍ لا افتراضاً**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-٢١، البند ١٦.)
    //
    // **لا تُرسَل إلّا لمن طلبها** (`?alternatives=true`) — **فعميلٌ
    // قديمٌ لا يحمل حمولتَها.** وافتراضاتُها فارغةٌ فلا يسقط شيء.
    //
    // **و`durationS` أعلاه معدَّلةٌ بسرعة السائق** — دلالةٌ قديمةٌ لا
    // تُكسر. **والمقارنةُ بين المسارات على `engineDurationS` وحدَها**
    // (البند ٤).
    @SerialName("route_id") val routeId: String = "",
    val target: String = "",
    @SerialName("weight_name") val weightName: String = "",
    @SerialName("engine_duration_s") val engineDurationS: Double = -1.0,
    val alternatives: List<RouteAlternative> = emptyList(),
) {
    /**
     * **أثمّةَ ما يكفي للملاحة؟**
     *
     * **ومسارٌ بلا مناوراتٍ يُرسم ولا يُرشِد** — ولا يسقط شيء.
     */
    val hasNavigation: Boolean
        get() = maneuvers.isNotEmpty() && cumulativeM.size == points.size
}

/**
 * **مناورةٌ واحدةٌ على المسار — بمفاهيم رحّال غو.**
 *
 * (المرحلة ٢، ٢٠٢٦-٠٨-٢٠.)
 *
 * **والمرجعُ `atDistanceM` لا `atIndex`** (تصحيحُ المالك): الفهرسُ
 * يتبدّل إن بُسِّطت الهندسةُ يوماً، **والمسافةُ على الطريق لا
 * تتبدّل.**
 *
 * **و`kind` نصٌّ لا تعداد**: نوعٌ جديدٌ من الخادم **يُقرأ نصّاً ولا
 * يُسقط التطبيق** — وتعدادُ كوتلن يرمي على قيمةٍ لا يعرفها.
 */
@Serializable
data class RouteManeuver(
    val kind: String = "UNKNOWN",
    val modifier: String? = null,
    @SerialName("at_distance_m") val atDistanceM: Double = 0.0,
    @SerialName("at_index") val atIndex: Int = 0,
    @SerialName("step_distance_m") val stepDistanceM: Double = 0.0,
    @SerialName("step_duration_s") val stepDurationS: Double = 0.0,
    /** **اختياريٌّ بالكامل** — ٨٣٪ من خطوات الرقّة بلا اسم. */
    @SerialName("street_name") val streetName: String? = null,
    @SerialName("roundabout_exit") val roundaboutExit: Int? = null,
    @SerialName("roundabout_name") val roundaboutName: String? = null,
)

/**
 * ══════════════════════════════════════════════════════════════════════
 * **صفحةٌ من سجلّ السائق**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-١٣: «الآن يجب أن نبني سجلّ الطلبات… يجب أن يعرف
 *  السائقُ ماذا عمل بالفترات السابقة» · «واسم سجلّ الطلبات أفضل».)
 *
 * **والاسمُ «سجلّ» لا «سابقة»**: «السابقة» نسبةٌ إلى الآن تُقرأ «ما مضى
 * وانتهى ولا شأنَ لك به»، **و«السجلّ» يقول إنّه مرجعٌ يُعاد إليه** —
 * وهو ما تسمّيه لوحةُ الإدارة، **فكلمةٌ واحدةٌ في المنصّة كلِّها.**
 */
@Serializable
data class HistoryPage(
    val orders: List<HistoryOrder> = emptyList(),
    val total: Int = 0,
)

/**
 * **طلبٌ منتهٍ** — بحاله وتاريخه وما جرى فيه.
 *
 * **ولا أجرةَ في هذا الردّ**: قِيس فوُجد أنّ المحرّك لا يرسل أجرَ
 * السائق مع الطلب — **حُذف من البطاقة بقرار المالك ٢٠٢٦-٠٨-٠٤** («لم
 * أطلبها أصلاً»)، **وموضعُه دفترُه**: المحفظةُ وكشفُ الحساب حيث يُقرأ
 * مجموعا.
 *
 * **وحقلٌ يُخترع هنا يُقرأ صفراً دائما** — ورقمُ أجرٍ صفريٌّ في سجلٍّ
 * أسوأُ من غيابه.
 *
 * **والحقولُ هي التي تقرؤها شاشةُ الويب حرفيّاً** — فلا يفترق سجلّان.
 */
@Serializable
data class HistoryOrder(
    val id: String = "",
    val number: Long = 0,
    val status: String = "",
    @SerialName("merchant_name") val merchantName: String = "",
    @SerialName("customer_name") val customerName: String = "",
    @SerialName("address_text") val addressText: String = "",
    val total: Long = 0,
    @SerialName("cash_due") val cashDue: Long = 0,
    @SerialName("fail_reason") val failReason: String = "",
    @SerialName("created_at") val createdAt: String = "",
    /** **أقيّمتُ متجرَه** — ومن قيّم لا يُعرض عليه الزرُّ ثانيةً. */
    @SerialName("merchant_rated") val merchantRated: Boolean = false,
    /** **وقف عند بابه فعلاً** — ومن لم يقف لا رأيَ له فيه. */
    @SerialName("can_rate_merchant") val canRateMerchant: Boolean = false,
    /**
     * **أيقبل متجرُه الإرجاع** — ومن لا يقبله لا يُعرض على سائقه زرٌّ
     * يُضغط فيُردّ.
     */
    /**
     * **ما اتُّفق عليه في الطلب الخاصّ** — ولا يُكتب في أعمدة المال.
     *
     * (قِيس في دورةٍ حقيقيّةٍ ٢٠٢٦-٠٨-١٣: طلبٌ خاصٌّ سُلِّم باتّفاق
     *  ٥٠٠٠ + ١٠٠٠، **وسجلُّه يقول «٠ ل.س».**)
     *
     * **والمنصّةُ توثّق ولا تحاسب** — فيبقى `total` صفراً عمداً، **وهو
     * صحيحٌ في الدفتر وكاذبٌ في عين صاحبه**: من فتح سجلَّه ليتذكّر ما
     * حمل وجد صفرا.
     */
    @SerialName("custom_goods_amount") val customGoods: Long? = null,
    /** ثمنُ البضاعة بالدولار بالسنتات (إن وُثّق بالدولار) — ٢٠٢٦-١١-٠٩. */
    @SerialName("custom_goods_usd") val customGoodsUsd: Long? = null,
    @SerialName("custom_fee") val customFee: Long? = null,
    @SerialName("merchant_accepts_returns") val acceptsReturns: Boolean = false,
    /**
     * **متى أُعيدت البضاعة** — وفارغٌ يعني في يده بعد.
     *
     * **والبضاعةُ التي تعذّر تسليمُها تبقى معه** — ومستحقُّ المتجر
     * مدفوعٌ على شيءٍ رجع. **فحتّى تُسجَّل الإعادةُ يبقى الدفترُ يقول
     * غيرَ الحقيقة.**
     */
    @SerialName("returned_at") val returnedAt: String? = null,
    /**
     * **المسافةُ التي قادها في الطلب بالمتر** (قرارُ المالك ٢٠٢٦-١١-٠٥) — من قبوله حتّى
     * خرج من يده، **وفارغةٌ** قبل أن يحسبها المحرّك (أو من محرّكٍ قديم).
     */
    @SerialName("drive_m") val driveM: Long? = null,
)

/**
 * **سببُ بلاغٍ كما يرسله المحرّك** — رمزٌ ومن هو عليه.
 *
 * **والرموزُ من الخادم لا تُكتب في التطبيق**: قائمةٌ في مكانين تفترق
 * حين يُضاف سببٌ في أحدهما، **فيرسل التطبيقُ رمزاً لا يعرفه الخادم.**
 */
@Serializable
data class ReportReason(
    val code: String = "",
    /** `merchant` · `customer` · فارغٌ لـ«سببٌ آخر». */
    val against: String = "",
)

@Serializable
data class ReportReasons(val reasons: List<ReportReason> = emptyList())

/**
 * **تقييمُ السائق للمتجر — محوران لا نجمةٌ واحدة.**
 *
 * **«المتجر سيّئ» لا تُصلح شيئا**: أبطيءٌ في التجهيز أم سيّئُ التعامل؟
 * **والمكتبُ يعالج الاثنين بطريقتين** — فيُسأل عنهما منفصلين.
 */
@Serializable
data class MerchantRatingInput(
    @SerialName("speed_stars") val speedStars: Int,
    @SerialName("conduct_stars") val conductStars: Int,
)

/** **ما يُرسَل في البلاغ** — رمزُ السبب وتفصيلٌ اختياريّ. */
@Serializable
data class ReportInput(val reason: String, val note: String = "")


// ═══════════════════════════════════════════════════════════════════════
// **ارتباطُ الأثر بالمسار — المرحلة ٨ب**
// ═══════════════════════════════════════════════════════════════════════
//
// **ولا كلمةَ محرّكٍ فيها** — قراءاتٌ تُرسَل وحكمٌ يعود.

/** **قراءةُ موضعٍ تُرسَل للمقارنة.** */
@Serializable
data class CorrelationFix(
    val lat: Double,
    val lng: Double,
    @SerialName("accuracy_m") val accuracyM: Double,
    @SerialName("at_ms") val atMs: Long,
)

/**
 * **حكمُ الخادم.**
 *
 * **و`status` نصٌّ لا تعداد** — فردٌّ بحالةٍ لا نعرفها **يُقرأ ولا
 * يُسقط التطبيق** (كما في كلّ عقود المشروع).
 */
@Serializable
data class CorrelationVerdict(
    val status: String = "INSUFFICIENT_DATA",
    @SerialName("evidence_age_ms") val evidenceAgeMs: Long = 0,
)

/**
 * **طلب تعديل من الكابتن** (قرار المالك ٢٠٢٦-١١-١٠) — بالطلب العادي: سطر «ناقص» أو «الزبون لغاه»
 * أو «انزاد صنف»، **والمكتب يوافق أو يرفض.** (`orders.EditRequestView` بالمحرّك — نفس الأسماء.)
 *
 * `status`: `pending` · `approved` · `rejected` · `superseded` · `stale` (الطلب تغيّر) · `closed` · `withdrawn` (الكابتن سحبه).
 */
@Serializable
data class DriverEditRequest(
    val id: String = "",
    val status: String = "",
    val lines: List<DriverEditRequestLine> = emptyList(),
    val adds: List<DriverEditRequestAdd> = emptyList(),
    val note: String = "",
    @SerialName("old_total") val oldTotal: Long = 0,
    @SerialName("new_total") val newTotal: Long = 0,
    @SerialName("reject_reason") val rejectReason: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class DriverEditRequestLine(
    @SerialName("item_id") val itemId: String = "",
    val name: String = "",
    val action: String = "",
    @SerialName("old_qty") val oldQty: Int = 0,
    @SerialName("new_qty") val newQty: Int = 0,
    @SerialName("unit_price") val unitPrice: Long = 0,
)

@Serializable
data class DriverEditRequestAdd(
    val name: String = "",
    val qty: Int = 1,
    val price: Long = 0,
    @SerialName("merchant_id") val merchantId: String = "",
    @SerialName("merchant_name") val merchantName: String = "",
)

/** **ردّ «آخر طلب تعديل»** — و`null`: ما في. */
@Serializable
data class DriverEditRequestReply(val request: DriverEditRequest? = null)

/**
 * **«اطلب تعديل الأجرة» لطلب الواتساب** (قرار المالك ٢٠٢٦-١١-١٨) — الكابتن بيكتب الأجرة الجديدة والسبب،
 * **والإدارة توافق أو ترفض.** (`orders.FeeRequestView` بالمحرّك — نفس الأسماء.)
 *
 * `status`: `pending` · `approved` · `rejected` · `stale` (الأجرة تغيّرت من وقت الطلب).
 */
/** **اتّجاهُ الأمانة** (قرارُ المالك ٢٠٢٦-١١-١٩) — `send` من عنوان الزبون للمستلِم، وغيرُه «أستقبل». */
fun isAmanahSend(direction: String?): Boolean = direction == "send"

@Serializable
data class DriverFeeRequest(
    val id: String = "",
    val status: String = "",
    @SerialName("old_fee") val oldFee: Long = 0,
    val fee: Long = 0,
    val reason: String = "",
    @SerialName("reject_reason") val rejectReason: String = "",
    @SerialName("created_at") val createdAt: String = "",
)

/** **ردّ «آخر طلب أجرة»** — و`null`: ما في. */
@Serializable
data class DriverFeeRequestReply(val request: DriverFeeRequest? = null)

/**
 * **دقّةُ الخريطة للطلب** (قرارُ المالك ٢٠٢٦-١٢-٠٢، `map_precision` من المحرّك).
 *
 * **حكمُ المحرّك لا حكمُ التطبيق**: مصدرُ الباب (`saved` محفوظٌ · `learned` متعلَّمٌ من تسليمات سابقة)،
 * وجودةُ الدبّوس وشكُّه، وأقربُ معلمٍ معتمد، **ومسافةُ لوحة «آخر الطريق» من إعدادات اللوحة.**
 */
@Serializable
data class MapPrecision(
    @SerialName("door_source") val doorSource: String = "",
    @SerialName("door_learned_n") val doorLearnedN: Int = 0,
    @SerialName("pin_quality") val pinQuality: Int = 100,
    @SerialName("pin_doubtful") val pinDoubtful: Boolean = false,
    @SerialName("landmark_name") val landmarkName: String = "",
    @SerialName("landmark_m") val landmarkM: Double? = null,
    @SerialName("panel_m") val panelM: Long = 150,
)
