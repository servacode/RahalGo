package com.rahalgo.shared.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * ══════════════════════════════════════════════════════════════════════
 * **ما يراه الزبونُ في السوق — كما يرسله المحرّك**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **ولا متاجرَ فيه** (`customer_handlers.go`: «المتاجرُ مخفيّةٌ عن الزبون
 * بالكامل») — **المنصّةُ سوقٌ يجلب منها**، وهو يشتري «من رحّال» لا «من
 * مطعم فلان». (قرارُ المالك ٢٠٢٦-٠٨-٠٥.)
 *
 * **وحقلٌ يصل الجهازَ يُقرأ** — حجبٌ في الشاشة ولا يفرضه المحرّك ليس
 * حجبا.
 */
@Serializable
data class HomePage(
    val banners: List<Banner> = emptyList(),
    val categories: List<Category> = emptyList(),
    val sections: List<Section> = emptyList(),
    @SerialName("support_phone") val supportPhone: String = "",
    /** **مهلةُ اللافتة والجولة** — من الإعدادات لا من الشاشة. */
    @SerialName("banner_auto") val bannerAuto: Boolean = false,
    @SerialName("banner_every_ms") val bannerEveryMs: Int = 0,
    @SerialName("rail_auto") val railAuto: Boolean = false,
    @SerialName("rail_every_ms") val railEveryMs: Int = 0,
    /**
     * **شريطُ «متاجر مميّزة»** (قرارُ المالك ٢٠٢٦-١٠-١٨) — بترتيب الأدمن ثمّ
     * الاسم، **وغيابُه من خادمٍ أقدم = لا شريط.**
     */
    @SerialName("featured_stores") val featuredStores: List<FeaturedStore> = emptyList(),
)

/** **مربّعٌ في شريط «متاجر مميّزة»** — شعارٌ واسم، والضغطةُ تفتح صفحتَه. */
@Serializable
data class FeaturedStore(
    val id: String = "",
    val name: String = "",
    @SerialName("logo_url") val logoUrl: String? = null,
    @SerialName("logo_thumb_url") val logoThumbUrl: String? = null,
    @SerialName("open_now") val openNow: Boolean = true,
    @SerialName("opens_at") val opensAt: String? = null,
)

/** **رأسُ صفحة المتجر.** */
@Serializable
data class StoreHeader(
    val id: String = "",
    val name: String = "",
    @SerialName("logo_url") val logoUrl: String? = null,
    @SerialName("logo_thumb_url") val logoThumbUrl: String? = null,
    @SerialName("open_now") val openNow: Boolean = true,
    @SerialName("opens_at") val opensAt: String? = null,
    @SerialName("prep_minutes") val prepMinutes: Int = 0,
    /** **إغلاقٌ طارئ** — «مسكّر — إغلاق طارئ» بدل الدوام (قرارُ المالك ٢٠٢٦-١٠-٢٨). */
    @SerialName("emergency_closed") val emergencyClosed: Boolean = false,
    /** **«أسعاره ممكن تتغيّر»** — تنبيهٌ إعلاميّ فقط (قرارُ المالك ٢٠٢٦-١٢-٠٦). */
    @SerialName("price_may_change") val priceMayChange: Boolean = false,
    /** **دوامُ اليوم** — يُعرض بدل «مفتوح هلّق» (ملاحظةُ المالك ٢٠٢٦-١٠-١٨). */
    val today: TodayHours = TodayHours(),
)

/** **دوامُ المتجر اليومَ** — ٢٤ ساعة، أو من … لـ …، أو مغلقٌ اليوم. */
@Serializable
data class TodayHours(
    val closed: Boolean = false,
    @SerialName("open_24h") val open24h: Boolean = false,
    val open: String = "",
    val close: String = "",
)

/** **قسمُ منصّةٍ وأصنافُ المتجر فيه** — الصنفُ بشكل القسم حرفاً (`Item`). */
@Serializable
data class StoreSection(
    val id: String = "",
    val name: String = "",
    val icon: String = "",
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
    val items: List<Item> = emptyList(),
)

/** **A market section of the store page with its item count** — `GET /public/stores/{id}/summary`. */
@Serializable
data class StoreSectionCount(
    val id: String = "",
    val name: String = "",
    val icon: String = "",
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
    val count: Int = 0,
)

/** **The store page head** (2026-11-07) — header and sections; items come in pages. */
@Serializable
data class StoreSummary(
    val store: StoreHeader = StoreHeader(),
    val sections: List<StoreSectionCount> = emptyList(),
    val total: Int = 0,
    /** **كم صنفاً عليه عرضٌ ساري** (٢٠٢٦-١١-١٢) — زرُّ «🔥 العروض»؛ وصفرُه (أو خادمٌ قديم) لا زرّ. */
    val offers: Int = 0,
)

/** **One page of a store's items** — `GET /public/stores/{id}/items`; `total` on the first page only. */
@Serializable
data class StoreItemsPage(
    val items: List<Item> = emptyList(),
    @SerialName("next_after") val nextAfter: String = "",
    val total: Int = -1,
)

/** **صفحةُ متجر** — `GET /public/stores/{id}`. */
@Serializable
data class StorePage(
    val store: StoreHeader = StoreHeader(),
    val sections: List<StoreSection> = emptyList(),
)

/**
 * **لافتةٌ كما يرسلها المحرّك** — `catalog.Banner`.
 *
 * **و`target` لا `link_url`**: كان الاسمُ مخترَعاً **فيُقرأ فارغاً
 * دائماً** — وحقلٌ لا وجودَ له في الردّ يسقط إلى قيمته الافتراضيّة
 * بلا خطأ (`ignoreUnknownKeys`)، **فتُقرأ اللافتةُ بلا وجهةٍ أبدا.**
 */
@Serializable
data class Banner(
    val id: String = "",
    val title: String = "",
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
    /** **وجهةُ الضغطة** — وفارغُها لافتةٌ تُرى ولا تُفتح. */
    val target: String = "",
    /**
     * **أوُلِّدت لها نسخٌ أصغر؟**
     *
     * **والصفوفُ القديمةُ بلا نسخ** — **ومن طلب مقاساً لم يُولَّد يأخذ
     * ٤٠٤ في وسط الشاشة.** فيُسأل هذا الحقلُ قبل أن يُشتقّ مسار.
     */
    val sizes: Boolean = false,
)

@Serializable
data class Category(
    val id: String = "",
    val name: String = "",
    val icon: String = "",
)

/**
 * **قسمٌ من السوق** — بصورته لا برمزه.
 *
 * **والسوقُ يُتصفَّح بالصور**: الزبونُ يعرف الشاورما من صورتها قبل أن
 * يقرأ اسمَها، **ورمزٌ رماديٌّ لعشرة أقسامٍ يجعلها كلَّها شيئاً واحدا.**
 */
@Serializable
data class Section(
    val id: String = "",
    val name: String = "",
    val icon: String = "",
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
    /**
     * **عدُّ الوجود** — **ما يخصّ مدينةَ الزبون، لا ما يُطلب الآن.**
     *
     * **وبه تُبنى بنيةُ السوق** (قرارُ المالك ٢٠٢٦-٠٩-١٦): **قسمٌ
     * عدُّه صفرٌ لا محتوى له فيُخفى**، **وقسمٌ له محتوىً يبقى وإن
     * كانت متاجرُه نائمة.**
     */
    val count: Int = 0,
    /**
     * **وما يُطلب في هذه اللحظة** — دوامٌ وإتاحةٌ وإغلاقٌ طارئ.
     *
     * **حالٌ تُقال لا بنيةٌ تُخفي** — **وإغلاقُ الساعة لا يمحو قسماً.**
     */
    @SerialName("orderable_now") val orderableNow: Int = 0,
)

/**
 * **صنفٌ معروض** — الشكلُ نفسُه في القسم والبحث والمفضّلة والعروض.
 *
 * **وشكلٌ ثانٍ يشبهه يفترق يوما** — كما افترقت المفضّلةُ في الويب.
 */
@Serializable
data class Item(
    val id: String = "",
    val name: String = "",
    val description: String = "",
    val price: Long = 0,
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
    val available: Boolean = true,
    /** **مصدرُه مغلقٌ الآن** — يُعرض ولا يُطلب. */
    @SerialName("source_closed") val sourceClosed: Boolean = false,
    @SerialName("source_opens_at") val sourceOpensAt: String? = null,
    @SerialName("section_id") val sectionId: String = "",
    @SerialName("section_name") val sectionName: String = "",
    /**
     * **سعرُ ما قبل الخصم — وفارغٌ حين لا خصم.**
     *
     * **والمشطوبُ هو ما يجعل الخصمَ خصما**: رقمٌ وحدَه رقم، **ورقمان
     * أحدُهما مشطوبٌ توفيرٌ يُرى.**
     */
    @SerialName("price_before") val priceBefore: Long? = null,
    @SerialName("discount_percent") val discountPercent: Int? = null,
    /**
     * **السعرُ بالدولار للعرض** (قرارُ المالك ٢٠٢٦-١٠-١٢، الخيار ١) — لمتجرٍ اختار
     * أن يرى زبونُه أسعارَه بالدولار. **و`price` بالليرة يبقى ما يُدفع.**
     */
    @SerialName("price_usd") val priceUsd: Double? = null,
    @SerialName("price_before_usd") val priceBeforeUsd: Double? = null,
    /** **متى ينتهي الحسم** (٢٠٢٦-١١-١٣) — لعدّاد «باقي ٣ أيام» على بطاقة الخصم؛ وفارغٌ: بلا نهاية. */
    @SerialName("offer_ends_at") val offerEndsAt: String? = null,
    /** سعرُ صرف المتجر — لعرض فروق الإضافات بالدولار. */
    @SerialName("exchange_rate") val exchangeRate: Double? = null,
    /**
     * **له خياراتٌ تُختار قبل الطلب** — حجمٌ أو إضافات.
     *
     * **والشاشةُ تحتاج أن تعرف قبل الضغطة**: صنفٌ بخياراتٍ يفتح نافذةَ
     * اختيار، وصنفٌ بلا خياراتٍ يدخل السلّةَ مباشرةً. **ولو لم يُعرف
     * إلّا بنداءٍ لكلّ بطاقةٍ لَكانت عشرون بطاقةً عشرين نداء.**
     *
     * **والمجموعةُ الإلزاميّةُ تُسقط الطلبَ كلَّه** إن لم تُرسَل
     * اختياراتُها — لا الصنفَ وحدَه.
     */
    @SerialName("has_options") val hasOptions: Boolean = false,
    /**
     * **اسمُ متجر الصنف** — سطرٌ تحت صورته في البطاقة (قرارُ المالك
     * ٢٠٢٦-١٠-١٥، عكسُ حجب المصدر). **وفارغٌ من خادمٍ أقدم.**
     */
    @SerialName("merchant_name") val merchantName: String? = null,
    /** **معرّفُ متجره** — به تُفتح صفحتُه من اسمه على البطاقة (٢٠٢٦-١٠-١٨). */
    @SerialName("merchant_id") val merchantId: String = "",
    /** **متجرُه «أسعاره ممكن تتغيّر»** — تنبيهُ السلّة (قرارُ المالك ٢٠٢٦-١٢-٠٦). */
    @SerialName("price_may_change") val priceMayChange: Boolean = false,
)

/**
 * **مجموعةُ خياراتٍ لصنف** — «الحجم» أو «يُضاف».
 *
 * **و`minSelect` هو الفرقُ بين إلزاميٍّ واختياريّ**: واحدٌ يعني «لا
 * يُطلب حتّى يُختار»، **وصفرٌ يعني «إن شئت».**
 */
@Serializable
data class ModifierGroup(
    val id: String = "",
    val name: String = "",
    @SerialName("min_select") val minSelect: Int = 0,
    @SerialName("max_select") val maxSelect: Int = 1,
    val options: List<ModifierOption> = emptyList(),
    /**
     * **طريقةُ السعر** (٢٠٢٦-١٠-٢٨): «weight» يُعرض فيها سعرُ كلّ وزنٍ كاملاً
     * لا «+فرق»، و«none» بلا سعر. وغيابُه (محرّكٌ قديم) «priced».
     */
    @SerialName("price_mode") val priceMode: String = "priced",
    /** **مجموعةُ مشروبات المتجر** — إن أرسلها المحرّك؛ وإلّا تُعرف باسمها. */
    @SerialName("store_drinks") val storeDrinks: Boolean = false,
) {
    /**
     * **مشروباتُ المتجر** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — كلُّ مشروبٍ بعدّاده،
     * ولا يُضرب بعدد الصنف. والمحرّكُ يعرفها بعلَمها، والنافذةُ باسمها.
     */
    val isDrinks: Boolean get() = storeDrinks || name.trim() == DRINKS_GROUP

    companion object {
        const val DRINKS_GROUP = "مشروبات"
    }
}

/** **خيارٌ واحدٌ وفرقُ سعره** — والفرقُ يُضاف إلى ثمن الصنف. */
@Serializable
data class ModifierOption(
    val id: String = "",
    val name: String = "",
    @SerialName("price_delta") val priceDelta: Long = 0,
    val available: Boolean = true,
    /** **فرقُ الإضافة بالدولار** لمتجرٍ يعرض بالدولار (٢٠٢٦-١٠-١٢) — والدفعُ بالليرة. */
    @SerialName("price_delta_usd") val priceDeltaUsd: Double? = null,
    /** **وزنُ الخيار بالغرام** لمجموعة «حسب الوزن». */
    val grams: Int? = null,
    /**
     * **مصغّرةُ صورة المشروب** (طلبُ المالك ٢٠٢٦-١٠-٣٠) — من قائمة مشروبات المتجر،
     * وغيابُها: أيقونةُ الكوب. **وتُحفظ مع السلّة** وسلّةٌ قديمةٌ بلاها تُقرأ `null`.
     */
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
)

/** **صنفٌ بتفصيله** — هو وخياراتُه معاً في نداءٍ واحد. */
@Serializable
data class ItemDetail(
    val item: Item = Item(),
    val modifiers: List<ModifierGroup> = emptyList(),
)

@Serializable
data class ItemsPage(
    val items: List<Item> = emptyList(),
    val total: Int = 0,
    /** **متاجرُ البحث المطابقةُ باسمها** — `/public/search/items` وحدَه؛ وغيابُه من خادمٍ أقدم = لا صفّ. */
    val stores: List<FeaturedStore> = emptyList(),
)

/**
 * **تسعيرةٌ قبل الإرسال** — من الخادم لا من الجهاز.
 *
 * **وحسبةٌ في الجهاز تفترق عمّا يُقيَّد في الطلب** — فيرى سعراً ويُحاسَب
 * بآخر، **وهي أسرعُ طريقةٍ لكسر الثقة.**
 */
@Serializable
data class Quote(
    /**
     * **ما تبدّل منذ أن رآه** (`CC`، ٢٠٢٦-٠٩-١٥).
     *
     * **وفارغةٌ حين لم يُرسِل ما كان يرى** — **فعميلٌ قديمٌ يبقى كما
     * كان.**
     */
    val changes: List<CartChange> = emptyList(),
    /**
     * **لا تُسعَّر هذه السلّةُ حتّى يُحسَم ما تبدّل.**
     *
     * **ولا يُعرَض مجموعٌ حينها** — **وصفرٌ يُقرأ سعراً.**
     */
    val blocked: Boolean = false,
    val subtotal: Long = 0,
    @SerialName("delivery_fee") val deliveryFee: Long = 0,
    /** **ما أسقطه عرضُ التوصيل المجاني** (٢٠٢٦-١٠-٢٦) — و`deliveryFee` بعده. */
    @SerialName("free_waived") val freeWaived: Long = 0,
    /** **مصدرُ الإعفاء** — `campaign` · `stamp` (بطاقة رحّال غو) · `daily` (كرت اليوم) (٢٠٢٦-١١-٢٧). */
    @SerialName("free_source") val freeSource: String = "",
    /** **ما يُدفع من رصيد الجوائز** (٢٠٢٦-١١-٢٣) — و`total` بعده. */
    @SerialName("prize_discount") val prizeDiscount: Long = 0,
    val total: Long = 0,
    /**
     * **وتعدُّدُ المتاجر في الطلب** (٢٠٢٦-١٠-١٤) — كم متجراً، وسقفُها، وأجرةُ
     * التوصيل وحدَها، وما زِيد لأجل المتجر الثاني بحسب بُعده.
     */
    val sources: Int = 1,
    @SerialName("max_sources") val maxSources: Int = 2,
    @SerialName("too_many_sources") val tooManySources: Boolean = false,
    @SerialName("base_fee") val baseFee: Long = 0,
    @SerialName("sources_fee") val sourcesFee: Long = 0,
    /** **خارجَ نطاق التوصيل** — لا سعرَ ولا طلب. */
    @SerialName("out_of_zone") val outOfZone: Boolean = false,
    /**
     * **مُغطّاةٌ جغرافيّاً وخارجَ وقتها** (`ZH`، ٢٠٢٦-٠٩-١٤).
     *
     * **وهي غيرُ `outOfZone` بقصد** — **وعنوانٌ في قلب الحيّ المخدوم
     * ليس خارجَ التغطية، والساعةُ هي المانع.** **ومن خلطهما أخبر
     * زبوناً أنّ المنصّةَ لا تصله أبداً وهي تصله كلَّ صباح.**
     *
     * **والرسمُ يبقى معروضاً** — فالعنوانُ مُغطّىً والرقمُ صحيح.
     */
    @SerialName("zone_closed") val zoneClosed: Boolean = false,
    /**
     * **متى يُقبَل طلبٌ إلى هذا العنوان** — RFC 3339، وفارغٌ يعني
     * «لا موعدَ معلوم».
     *
     * **وهو تقاطعُ المنصّةِ والمنطقة** — **لا موعدُ المنطقة وحدَها.**
     */
    @SerialName("next_available_at") val nextAvailableAt: String = "",
    /**
     * **حالُ الإتاحة كلُّها** (`AV`، ٢٠٢٦-٠٩-١٤) — **سببٌ واحدٌ يُعرَض.**
     *
     * **وتجمع ما كانت الشاشةُ تجمعه بنفسها**: وضعَ الإطلاق ودوامَ
     * المنصّة والجغرافيا الإداريّةَ والتغطيةَ ووقتَ المنطقة ودوامَ
     * المتجر.
     *
     * **وفارغٌ يعني عميلاً يكلّم محرّكاً لا يرسلها** — **فيتصرّف
     * بالحقول القديمة كما كان.**
     */
    val availability: Availability? = null,
)

/** **ما يقوله المحرّكُ قبل أن يضغط الزبون.** */
@Serializable
data class Availability(
    val available: Boolean = true,
    val reason: String = "",
    /** **رمزُ الخطأ الذي سيردّ به الإنشاء** — للمقارنة لا للعرض. */
    @SerialName("order_code") val orderCode: String = "",
    /** **نصُّ المالك** — يغلب نصَّ التطبيق. */
    val message: String = "",
    @SerialName("next_available_at") val nextAvailableAt: String = "",
    /**
     * **متى يُغلَق التوصيلُ المفتوحُ الآن لهذا العنوان** — RFC 3339
     * (Batch 5). **وفارغٌ يعني «مفتوحٌ بلا حدّ»** (منطقةٌ بلا جدولٍ سارٍ،
     * أو مغلقةٌ أصلاً). **وبه يُسلّح مُوقِّتُ الحدِّ لحدِّ إغلاقِ المنطقة.**
     */
    @SerialName("next_close_at") val nextCloseAt: String = "",
    /** **اسمُ المدينة أو المحافظة حين يُعرَف** — ولا يُسمّى ما لا يُعرَف. */
    @SerialName("place_name") val placeName: String = "",
)

/** **معاينةُ كود الخصم** — قبل أن يُرسَل الطلب. */
@Serializable
data class PromoPreview(
    val valid: Boolean = false,
    val discount: Long = 0,
    val total: Long = 0,
    val reason: String = "",
    /** **أسقط الخصمُ أو تبدّل؟** (`PR`، ٢٠٢٦-٠٩-١٥). */
    val changes: List<CartChange> = emptyList(),
)

/**
 * ══════════════════════════════════════════════════════════════════════
 * **تبدّلٌ واحدٌ باسمه** (`CC`/`PR`)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **والمحرّكُ يعرف أيَّ صنفٍ نفد وأيَّ سعرٍ تبدّل** — **فلا يُقرأ رمزٌ
 * واحدٌ لا يقول أيَّها.**
 *
 * **والاسمُ يُرسَل ليُعلَّم سطرُه** — **ومن قيل له «تبدّل شيءٌ» ولم
 * يُقَل أيُّه قرأ سلّتَه سطراً سطرا.**
 */
@Serializable
data class CartChange(
    val type: String = "",
    @SerialName("menu_item_id") val menuItemId: String = "",
    val name: String = "",
    /** **اسمُ الخيار الذي نفد** — مع `product_unavailable` وحدَه، والصنفُ قائم. */
    val option: String = "",
    val qty: Int = 0,
    @SerialName("old_value") val oldValue: Long = 0,
    @SerialName("new_value") val newValue: Long = 0,
)

/**
 * **عرضٌ من المنصّة** — يُرى بلا أن يُبحث عنه.
 *
 * **والفرقُ عن كود الخصم**: الكودُ يُكتب والعرضُ يُرى — **ومن لم يسمع
 * بالكود لا يستفيد منه ولا يعلم أنّه فاته.**
 *
 * **والسعران يُحسبان في الخادم** — حسبةٌ في الجهاز تفترق عمّا يُقيَّد في
 * الطلب، **فيرى سعراً ويُحاسَب بآخر.**
 */
@Serializable
data class Offer(
    val id: String = "",
    val kind: String = "",
    val title: String = "",
    val body: String = "",
    @SerialName("image_url") val imageUrl: String? = null,
    val href: String = "",
    @SerialName("menu_item_id") val menuItemId: String? = null,
    @SerialName("item_name") val itemName: String = "",
    @SerialName("item_image_url") val itemImageUrl: String? = null,
    @SerialName("price_before") val priceBefore: Long = 0,
    @SerialName("price_after") val priceAfter: Long = 0,
    @SerialName("discount_percent") val discountPercent: Int? = null,
    @SerialName("ends_at") val endsAt: String? = null,
    /**
     * **سارٍ الآن — يقوله الخادمُ ولا يُستنتج في الشاشة.**
     *
     * **وشرطٌ يُحسب في موضعين يفترق يوما** فتُعرض عروضٌ انتهت.
     */
    val live: Boolean = false,
    /** **للصنف خياراتٌ تُختار** — وشاشةُ العروض تفتح النافذةَ بدل الإضافة. */
    @SerialName("has_options") val hasOptions: Boolean = false,
    /** **اسمُ المتجر** — سطرٌ تحت اسم الصنف (قرارُ المالك ٢٠٢٦-١٠-١٥). */
    @SerialName("merchant_name") val merchantName: String? = null,
)

@Serializable
data class OffersPage(val offers: List<Offer> = emptyList())

/**
 * **مدنُ المنصّة** — (`GET /api/v1/public/cities`).
 *
 * **ومركزُها ونصفُ قطرِها يخرجان معها**: من اختار مدينةً بيده يتصفّح
 * من مركزها، **ومن أراد أن يعرف أهو داخلَها يقيس بنفسه بلا نداءٍ ثانٍ.**
 */
@Serializable
data class CitiesPage(val cities: List<City> = emptyList())

@Serializable
data class City(
    val id: String = "",
    val name: String = "",
    val lat: Double = 0.0,
    val lng: Double = 0.0,
    @SerialName("radius_m") val radiusM: Int = 0,
)

/**
 * **حالُ دعواته** — ورمزُه ورابطُه.
 *
 * **والرابطُ يُبنى في الخادم لا في الجهاز**: عنوانُ الموقع يتغيّر من
 * نشرٍ إلى نشر، **ورابطٌ يُركَّب في الجهاز يحمل عنوانَ من ركّبه.**
 */
@Serializable
data class Referral(
    val code: String = "",
    val link: String = "",
    val invited: Int = 0,
    /** **من دُعوا وطلبوا فعلا** — لا من سجّلوا وحدَهم. */
    val rewarded: Int = 0,
    val earned: Long = 0,
    /**
     * **ما سيناله عن الدعوة القادمة** — والرقمُ يُقال قبل الفعل.
     *
     * **ووعدٌ مبهمٌ لا يُحرّك أحدا**: «ادعُ أصدقاءك» لا تعني شيئاً،
     * **و«ادعُ صديقاً واربح ٥٬٠٠٠» تعني.**
     */
    @SerialName("next_reward") val nextReward: Long = 0,
    /** **مكافآتُ الأولى والثانية والثالثة** — والصورةُ كاملةٌ تُقنع. */
    val tiers: List<Long> = emptyList(),
    val rest: Long = 0,
    /**
     * **متى تُصرف** — `signup` أو `first_order`.
     *
     * **والشرطُ يُقال لا يُفترض**: كُتب في الويب «تُصرف عند أوّل طلب»
     * **والإعدادُ يقول عند التسجيل** — **ووعدٌ يخالف ما يقع أسوأُ من
     * ألّا يُوعَد.**
     */
    @SerialName("reward_on") val rewardOn: String = "",
)
