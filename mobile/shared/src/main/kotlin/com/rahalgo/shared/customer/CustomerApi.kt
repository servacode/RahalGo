package com.rahalgo.shared.customer

import com.rahalgo.shared.model.Availability
import com.rahalgo.shared.model.CitiesPage
import com.rahalgo.shared.model.HomePage
import com.rahalgo.shared.model.ItemDetail
import com.rahalgo.shared.model.ItemsPage
import com.rahalgo.shared.model.OffersPage
import com.rahalgo.shared.model.Quote
import com.rahalgo.shared.model.Referral
import com.rahalgo.shared.model.StorePage
import com.rahalgo.shared.model.Reputation
import com.rahalgo.shared.net.Ack
import com.rahalgo.shared.net.ApiClient
import io.ktor.http.HttpMethod
import io.ktor.http.encodeURLParameter
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * ══════════════════════════════════════════════════════════════════════
 * **أبوابُ الزبون — كما تناديها شاشاتُ الويب حرفيّا**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (`web/apps/rahalgo/src/app/(site)/` — قِيست نداءاتُها بندا بند.)
 *
 * **ومسارٌ ثانٍ للتطبيق كان سيفترق**: تُشدَّد قاعدةٌ في الويب وتُنسى في
 * الهاتف، **فيطلب الزبونُ من طريقٍ بلا حدٍّ يحرسه.**
 *
 * **ولا منطقَ عملٍ هنا** (`GROUND-RULES.md` §7.2 البند ٥): السعرُ
 * والتوصيلُ والخصمُ يحسبها المحرّك — **وهذه تنادي وتُعيد ما قيل.**
 */
class CustomerApi(private val api: ApiClient) {

    // ══════════════════════════════════════════════════════════════════
    // **التصفّح — عامٌّ بلا حساب**
    // ══════════════════════════════════════════════════════════════════
    //
    // **ومن فتح التطبيقَ يتصفّح قبل أن يدخل** — وبابٌ يطلب حساباً ليُرى
    // سعرٌ يُغلق قبل أن يُفتح.

    // ══════════════════════════════════════════════════════════════════
    // **وكلُّ نداءِ تصفّحٍ يحمل موضعَه**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-٢٠: «مو معقول شخصٌ بالشام يطلب من الرقّة».)
    //
    // **والخادمُ يُرشِّح بالمدينة والمسافة** — انظر `city_filter.go`.
    // **ونداءٌ بلا موضعٍ لا يُرشَّح**، فالتطبيقُ القديمُ يرى ما كان يرى.

    /** **الصفحةُ الأولى** — لافتاتٌ وتصنيفاتٌ وأقسامُ سوق. */
    suspend fun home(): HomePage =
        api.raw("/api/v1/public/home" + BrowseScope.query('?'))

    /** **مدنُ المنصّة الفعّالة** — ليقول «أنت تتسوّق في…» وليُبدَّل. */
    suspend fun cities(): CitiesPage = api.raw("/api/v1/public/cities")

    /** **أصنافُ السوق كلُّها بلا قسم** — الرئيسيةُ حين لا يُختار قسم. */
    suspend fun allItems(): ItemsPage =
        api.raw("/api/v1/public/items" + BrowseScope.query('?'))

    /**
     * **أصنافُ السوق التي عليها حسمٌ ساريٌ وحدَها** — صفحةُ العروض بالبطاقة والشبكة
     * نفسِها كالتسوّق (ملاحظةُ المالك ٢٠٢٦-١١-١٣).
     */
    suspend fun offerItems(): ItemsPage =
        api.raw("/api/v1/public/items?offers=1" + BrowseScope.query('&'))

    /** **أصنافُ قسم** — من كلّ المصادر مختلطةً بلا اسم متجر. */
    suspend fun sectionItems(sectionId: String): ItemsPage =
        api.raw("/api/v1/public/sections/$sectionId/items" + BrowseScope.query('?'))

    /**
     * **صفحةُ متجر** — رأسُه وأصنافُه مجموعةً بأقسام المنصّة (٢٠٢٦-١٠-١٨).
     *
     * **وبموضعه كسائر التصفّح** — متجرٌ خارجَ سوقه يُردّ ٤٠٤.
     */
    suspend fun store(storeId: String): StorePage =
        api.raw("/api/v1/public/stores/$storeId" + BrowseScope.query('?'))

    /**
     * **Store page head** (owner 2026-11-07: «ما يصير يكون بطيء») — the header and the market
     * sections with their counts; the items come page by page from [storeItems].
     */
    suspend fun storeSummary(storeId: String): com.rahalgo.shared.model.StoreSummary =
        api.raw("/api/v1/public/stores/$storeId/summary" + BrowseScope.query('?'))

    /** **One page of a store's items** — for a section or a search inside the store. */
    suspend fun storeItems(
        storeId: String,
        section: String = "",
        query: String = "",
        after: String = "",
        limit: Int = 40,
        /** **العروضُ وحدَها** (٢٠٢٦-١١-١٢) — عبر الأقسام. */
        offers: Boolean = false,
    ): com.rahalgo.shared.model.StoreItemsPage {
        val p = buildList {
            add("limit=$limit")
            if (section.isNotEmpty()) add("section=$section")
            if (offers) add("offers=1")
            if (query.isNotBlank()) add("q=" + query.trim().encodeURLParameter())
            if (after.isNotEmpty()) add("after=" + after.encodeURLParameter())
        }
        return api.raw("/api/v1/public/stores/$storeId/items?" + p.joinToString("&") + BrowseScope.query('&'))
    }

    /**
     * **صنفٌ بخياراته** — يُنادى حين تُضغط بطاقةٌ عليها `hasOptions`.
     *
     * **ولا يُنادى لكلّ بطاقة**: عشرون بطاقةً تعني عشرين نداءً على شبكةِ
     * الرقّة، **والعلامةُ في القائمة تكفي لمعرفة من يحتاجه.**
     */
    suspend fun itemDetail(itemId: String): ItemDetail =
        api.raw("/api/v1/public/items/$itemId")

    /**
     * **«يُطلب معه»** — مشروبٌ ومقبّلاتٌ وحلوى تُعرض على من ملأ سلّته.
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-٢٢: «حركةٌ ذكيّةٌ بالأكل تعرض عليه كولا أو
     *  عيران، هي أكثرُ شيءٍ تنطلب».)
     *
     * **وما في السلّة يُستثنى** — **واقتراحُ ما اشتراه يقول له إنّا لا
     * نقرأ سلّته.**
     */
    suspend fun suggest(exclude: List<String>): ItemsPage {
        val tail = exclude.joinToString("") { "&exclude=" + it }
        val scope = BrowseScope.query('?')
        // **ولا اقتراحَ بلا موضع** — المحرّكُ يردّ فارغاً، **ونداءٌ نعرف
        // أنّه فارغٌ نداءٌ مهدور.**
        if (scope.isEmpty()) return ItemsPage()
        return api.raw("/api/v1/public/suggest" + scope + tail)
    }

    /**
     * **بحثٌ في الأصناف.**
     *
     * **وحرفان حدُّه الأدنى** (كما في الويب) — **وحرفٌ واحدٌ يجلب السوقَ
     * كلَّه** فيبطئ ولا يفيد.
     */
    suspend fun search(query: String): ItemsPage =
        api.raw("/api/v1/public/search/items?q=" + query.trim() + BrowseScope.query('&'))

    /** **العروضُ الساريةُ وحدَها** — والسريانُ يقوله الخادم. */
    suspend fun offers(): OffersPage =
        api.raw("/api/v1/public/offers" + BrowseScope.query('?'))

    // ══════════════════════════════════════════════════════════════════
    // **الطلب**
    // ══════════════════════════════════════════════════════════════════

    /**
     * **تسعيرةٌ قبل الإرسال** — الأصنافُ والنقطةُ فتُردّ الأرقام.
     *
     * **ولا تُحسب في الجهاز**: رسمُ المنطقة يتبدّل من اللوحة، **وحسبةٌ
     * محلّيّةٌ تفترق عمّا يُقيَّد.**
     */
    suspend fun quote(
        items: List<CartLine>,
        lat: Double,
        lng: Double,
        /**
         * **ما كان معروضاً على شاشته** — **يُقارَن به ولا يُصدَّق منه
         * حكم** (`CC`، ٢٠٢٦-٠٩-١٥).
         */
        expected: Map<String, Any>? = null,
    ): Quote =
        api.call(
            "/api/v1/public/quote",
            HttpMethod.Post,
            QuoteInput(items, lat, lng, expected?.let { toExpected(it) }),
        )

    /**
     * ══════════════════════════════════════════════════════════════════
     * **أيُقبَل طلبٌ إلى هذا العنوان؟ — قبل أن يملأ سلّة** (`PC`)
     * ══════════════════════════════════════════════════════════════════
     *
     * **ولا سلّةَ في السؤال** — **السؤالُ عن العنوان لا عن البضاعة**،
     * **وبوّابةُ المتجر تُتخطّى وحدَها في المحرّك.**
     *
     * **ومحرّكُ الإتاحة هو هو** (الدفعةُ الثالثة) — **ولا حسبةَ في
     * الجهاز.**
     */
    suspend fun availability(lat: Double, lng: Double): Availability =
        api.raw("/api/v1/public/availability?lat=$lat&lng=$lng")

    /**
     * ══════════════════════════════════════════════════════════════════
     * **نيّةُ التوسّع — «أضِف منطقتي» و«أخبرني»** (`CR`، ٢٠٢٦-٠٩-١٤)
     * ══════════════════════════════════════════════════════════════════
     *
     * **ولا تُرسَل النيّةُ حكماً** — **والخادمُ يُعيد قراءةَ الإتاحة
     * ويقرّر أيَّ نيّةٍ تصلح.** **وما يُرسَل هنا يُقارَن بما يقضيه،
     * فإن خالفه رُدّ** (`reason_mismatch`) — **ولا يُقلَب صامتاً.**
     */
    suspend fun demand(lat: Double, lng: Double, kind: String, addressText: String): DemandResult =
        api.call(
            "/api/v1/demand",
            HttpMethod.Post,
            DemandInput(lat, lng, kind, addressText),
        )

    /** **ويُلغى الاشتراكُ لمن أراد** — ولا يُحبَس أحدٌ في تسويقٍ دائم. */
    suspend fun cancelDemand(lat: Double, lng: Double): DemandCancel =
        api.call(
            "/api/v1/me/demand/cancel",
            HttpMethod.Post,
            PointInput(lat, lng),
        )

    /**
     * **يقول ما يفعله كودُ الخصم بلا أن يفعله.**
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-١٨: «كودُ الخصم أضف إليه زرَّ تطبيق… بحيث
     *  النتيجةُ تظهر بشكلٍ فوريٍّ للمستخدم أنّه تم خصمُ المبلغ حسب
     *  الكود».)
     *
     * **وكان يُرسَل مع الطلب وحدَه** — **فيعرف أثرَه بعد أن يطلب**،
     * ومن كتب كوداً منتهياً دفع ثمناً ظنّه أقلّ.
     */
    suspend fun previewPromo(
        code: String,
        subtotal: Long,
        deliveryFee: Long,
        /** **ما كان معروضاً من خصم** — **يُقارَن به** (`PR`). */
        expectedDiscount: Long? = null,
    ): PromoPreview =
        api.call(
            "/api/v1/promo/preview",
            HttpMethod.Post,
            PromoInput(code, subtotal, deliveryFee, expectedDiscount),
        )

    /** **يُرسل الطلب** — ويردّ الطلبَ كما قُيّد. */
    /**
     * ══════════════════════════════════════════════════════════════════
     * **يُنشئ الطلب — ومرّةً واحدةً مهما أُعيدت المحاولة**
     * ══════════════════════════════════════════════════════════════════
     *
     * (تدقيقُ الإطلاق ٢٠٢٦-٠٨-١٩ — BUG-001.)
     *
     * # ما كان يقع
     *
     * **الخادمُ يحرس هذا الباب منذ بُني** (`idempotency.go`)، **والتطبيقُ
     * لا يرسل المفتاح** — والوسيطُ يتخطّى الحراسةَ حين يكون فارغاً:
     * `if key == "" { next(); return }`.
     *
     * **فالحمايةُ مبنيّةٌ وغيرُ موصولة.** وتطبيقُ السائق يرسله في السحب
     * (`MeApi.requestPayout`) — **فالزبونُ وحدَه كان مكشوفا.**
     *
     * # والخطرُ ليس الضغطتين المتتاليتين
     *
     * **تلك يمنعها `enabled = !busy` في الشاشة.** والخطرُ أن يُنشأ
     * الطلبُ في الخادم **ثمّ تنقطع الشبكةُ قبل أن يصل الردّ**: يرى
     * «تعذّر» فيضغط ثانيةً — **فطلبان وسائقان وخصمان.**
     *
     * # فالمفتاحُ للمحاولة لا للضغطة
     *
     * **يُولَّد مرّةً حين يبدأ الإرسالُ ويبقى ما دام لم ينجح** — فإعادةُ
     * المحاولة تحمله نفسَه فيردّ الخادمُ الطلبَ الأوّلَ بعينه.
     * **ومفتاحٌ جديدٌ لكلّ ضغطةٍ لا يحمي من شيء.**
     */
    suspend fun createOrder(input: NewOrder, attemptKey: String): OrderRef =
        api.call("/api/v1/orders", HttpMethod.Post, input, idempotencyKey = attemptKey)

    /**
     * **طلبٌ خاصّ** — ما ليس في المنصّة.
     *
     * **ولا يُسأل عن سعرٍ ولا متجر**: هو يطلب ما لا نعرف سعرَه،
     * **والسائقُ يشتريه ويتّفق معه بعد الإسناد.** **وسؤالٌ لا جوابَ له
     * يُوقف من يملأ نموذجا.**
     */
    /** **ويُنشأ مرّةً واحدةً كذلك** — انظر `createOrder`. */
    suspend fun createCustom(input: NewCustom, attemptKey: String): OrderRef =
        api.call("/api/v1/orders/custom", HttpMethod.Post, input, idempotencyKey = attemptKey)

    /** **معلوماتُ حساب شام كاش وطلباتُ شحني الأخيرة.** */
    suspend fun shamcash(): ShamcashOverview = api.call("/api/v1/my/shamcash")

    /** **يرفع إيصالَ تحويل شام كاش** — يردّ معرّفَه ليُرسَل مع الطلب. */
    suspend fun uploadShamcashReceipt(fileName: String, bytes: ByteArray): CustomPhoto =
        photoJson.decodeFromString(CustomPhoto.serializer(), api.upload("/api/v1/my/shamcash/receipt", fileName, bytes))

    /** **طلبُ شحنٍ بشام كاش** — بمفتاح محاولةٍ كأبواب المال. */
    suspend fun requestShamcashTopup(
        amount: Long,
        txnRef: String,
        receiptId: String?,
        attemptKey: String,
        /** **`merchant` من تطبيق المتجر** (٢٠٢٦-١١-٢٦) — والفارغ بيقرّره الخادم. */
        asRole: String? = null,
    ): ShamcashTopupReply =
        api.call(
            "/api/v1/my/shamcash/topups",
            HttpMethod.Post,
            ShamcashTopupInput(amount, txnRef, receiptId, asRole),
            idempotencyKey = attemptKey,
        )

    /**
     * **يرفع صورةَ قائمة المشتريات أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١) — قبل الطلب، ويُرسَل معرّفُها
     * مع `createCustom` في `photoIds`. **والرفعُ نفسُه نقطةُ الصور الشخصيّة** (`POST /me/custom-photo`).
     */
    suspend fun uploadCustomPhoto(fileName: String, bytes: ByteArray): CustomPhoto =
        photoJson.decodeFromString(CustomPhoto.serializer(), api.upload("/api/v1/me/custom-photo", fileName, bytes))

    /**
     * **«اطلب الموقع منه» في الأمانة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — كـ«إحضار» المتجر: يصل صاحبَ
     * الأمانة رابطُ «أرسل موقعي» بالواتساب، **وإن لم تصل الرسالةُ** (`whatsappSent=false`)
     * يشاركه الزبونُ بنفسه (`waUrl`).
     */
    suspend fun requestHolderLocation(phone: String): com.rahalgo.shared.merchant.LocationRequest =
        api.call("/api/v1/my/location-requests", HttpMethod.Post, HolderLocationInput(phone))

    /** **أوصل موقعُ صاحب الأمانة؟** — يُسأل كلَّ ثوانٍ ما دام ينتظر. */
    suspend fun holderLocationRequest(id: String): com.rahalgo.shared.merchant.LocationRequestStatus =
        api.call("/api/v1/my/location-requests/$id")

    /**
     * **الزبونُ يؤكّد عرضَ الطلب المخصَّص ويختار طريقةَ الدفع** (Batch 2c).
     *
     * **يُرسِل ما رآه** — المبلغَ والنسخة — **فإن تبدّل العرضُ بينهما ردّ
     * الخادمُ `quote_changed`** فيُعاد جلبُ العرض الجديد. **والمحفظةُ لا
     * تُقبَل إلّا إن غطّى المتاحُ المبلغَ، ويُحجَز فوراً** (يحرسه المحرّك).
     *
     * **ويردّ الطلبَ كما صار** — بحالة التأكيد والحجز. **ومفتاحُ المحاولة
     * يحمله**، والمحرّكُ متكرّرٌ بالنسخة نفسِها لا يُحدث أثراً ثانيا.
     */
    suspend fun confirmQuote(
        orderId: String,
        paymentMethod: String,
        expectedTotal: Long,
        expectedQuoteVersion: Long,
        attemptKey: String,
        walletScope: String = "",
        tip: Long? = null,
    ): MyOrder =
        api.call(
            "/api/v1/orders/$orderId/confirm-quote",
            HttpMethod.Post,
            ConfirmQuoteInput(paymentMethod, expectedTotal, expectedQuoteVersion, walletScope, tip),
            idempotencyKey = attemptKey,
        )

    /**
     * **تبديلُ شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩) — `none` · `full` · `delivery`،
     * **لحد ما يوصل الكابتن للباب** (بعده `wallet_scope_locked`). **ويُرسَل المجموعُ الذي رآه** —
     * فإن تغيّر ردّ الخادمُ `order_changed`. **ومفتاحُ المحاولة يحمله** كأبواب المال.
     */
    suspend fun changeWalletScope(
        orderId: String,
        walletScope: String,
        expectedTotal: Long,
        attemptKey: String,
        payShamcash: Boolean? = null,
        tip: Long? = null,
    ): MyOrder =
        api.call(
            "/api/v1/orders/$orderId/wallet-scope",
            HttpMethod.Post,
            WalletScopeInput(walletScope, expectedTotal, payShamcash = payShamcash, tip = tip),
            idempotencyKey = attemptKey,
        )

    /**
     * **يُلغي طلباً في مهلته** — والمهلةُ من الخادم لا من حسبةِ الشاشة.
     *
     * **ولا سببَ معه** — (قرارُ المالك ٢٠٢٦-٠٨-١٥): الزبونُ حرٌّ في
     * طلبه، **وحقلٌ إلزاميٌّ ليُلغيَه ضريبةٌ على حقّه.**
     *
     * **والمحرّكُ يقرأ `note`** — **وكنتُ أرسل `reason`**: فما كتبه
     * كان يُطرح في الطريق ويُقيَّد الإلغاءُ بلا سببٍ على كلّ حال.
     */
    /**
     * **رفضُ السعر الجديد** (قرارُ المالك ٢٠٢٦-١٠-١٥) — حين رفعه المكتبُ بعد
     * الاستلام. **الطلبُ يبقى حيث هو، والمكتبُ يتّصل ويقرّر.**
     */
    /**
     * **«موقعك الصح هون؟»** (قرارُ المالك ٢٠٢٦-١٠-٢١) — نقطةُ عنوانه تصير البابَ الذي حفظه
     * السائق، أو **«لا، نقطتي صحيحة»** فلا يُسأل ثانيةً.
     */
    suspend fun acceptDropoffFix(orderId: String) {
        api.call<com.rahalgo.shared.net.Ack>(
            "/api/v1/orders/$orderId/accept-dropoff-fix", HttpMethod.Post, mapOf<String, String>(),
        )
    }

    suspend fun dismissDropoffFix(orderId: String) {
        api.call<com.rahalgo.shared.net.Ack>(
            "/api/v1/orders/$orderId/accept-dropoff-fix", HttpMethod.Delete, mapOf<String, String>(),
        )
    }

    suspend fun rejectQuote(orderId: String): MyOrder =
        api.call(
            "/api/v1/orders/$orderId/reject-quote",
            HttpMethod.Post,
            mapOf<String, String>(),
        )

    /**
     * **نقطةٌ من موقعه المباشر** (قرارُ المالك ٢٠٢٦-١٠-١٦) — آخرُها وحدَها تُحفظ، **وطلبُه في
     * طريقه وحدَه**: غيرُ ذلك يُردّ `live_location_inactive` فتقف المشاركة.
     */
    suspend fun shareLive(orderId: String, lat: Double, lng: Double, accuracyM: Double?): Int? =
        api.call<LiveAck>(
            "/api/v1/orders/$orderId/live-location",
            HttpMethod.Post,
            LiveInput(lat, lng, accuracyM),
        ).maxAccuracyM

    /**
     * **أجرةُ الطلب الخاصّ عند نقطة التسليم** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — أجرةُ منطقة التغطية إن فُعّلت
     * أجورُ المناطق، وإلّا الإعدادُ العامّ. (`GET /api/v1/public/custom-fee`، بلا دخول.)
     */
    suspend fun customFee(lat: Double, lng: Double, mode: String): CustomFeeQuote =
        api.raw("/api/v1/public/custom-fee?lat=$lat&lng=$lng&mode=" + mode.encodeURLParameter())

    /**
     * **جوابُ «إنت هلق بعنوان التوصيل؟»** (قرارُ المالك ٢٠٢٦-١١-٢٤) — `true` = لا، عم يطلب لشخص تاني:
     * **ما بينقبل موقعُه المباشر لهالطلب** والكابتنُ بيمشي عالعنوان المكتوب.
     */
    suspend fun setElsewhere(orderId: String, elsewhere: Boolean) {
        api.call<Ack>("/api/v1/orders/$orderId/elsewhere", HttpMethod.Put, ElsewhereInput(elsewhere))
    }

    /**
     * **«سلّتك ناطرتك»** (قرارُ المالك ٢٠٢٦-١١-٢٥) — يُبلغ الخادمَ حالَ السلّة (متجرُها وعددُ قطعها وبصمةُ
     * محتواها) ليرسل تذكيراً واحداً إن بقيت ساعةً بلا طلب. **والسلّةُ عندنا فقط**، فهذا بابُ علم الخادم بها.
     */
    suspend fun reportCartState(merchantId: String, itemsCount: Int, signature: String) {
        api.call<Ack>("/api/v1/my/cart-state", HttpMethod.Put, CartStateInput(merchantId, itemsCount, signature))
    }

    /** **سلّةٌ فُرّغت أو صارت طلباً** — يُلغى التذكير. */
    suspend fun clearCartState() {
        api.call<Ack>("/api/v1/my/cart-state", HttpMethod.Delete, mapOf<String, String>())
    }

    /** **«وقّف المشاركة»** — تُمحى النقطةُ فيعود الكابتنُ إلى الدبّوس. */
    suspend fun stopLive(orderId: String) {
        api.call<Ack>("/api/v1/orders/$orderId/live-location", HttpMethod.Delete, null)
    }

    // ══ الطرفُ الآخر يشارك موقعَه من تطبيقنا (قرارُ المالك ٢٠٢٦-١١-٢٨) ══

    /** **طلباتٌ أنا فيها الطرفُ الآخر** — المفتوحةُ وحدَها. */
    suspend fun partyOrders(): List<PartyView> =
        api.call<PartyOrdersPage>("/api/v1/my/party-orders").orders

    /** **بطاقةُ طلبٍ وحدَه** — وطلبُ غيري ٤٠٤. */
    suspend fun partyOrder(orderId: String): PartyView = api.call("/api/v1/my/party-orders/$orderId")

    /** **جوابُه «نعم/لا»** — `yes` تُجيز بدءَ المشاركة. */
    suspend fun partyAnswer(orderId: String, answer: String): PartyView =
        api.call("/api/v1/my/party-orders/$orderId/answer", HttpMethod.Post, PartyAnswerInput(answer))

    /** **نقطةٌ من موقعه** — وتردّ حدَّ الدقّة كما `shareLive`. */
    suspend fun shareParty(orderId: String, lat: Double, lng: Double, accuracyM: Double?): Int? =
        api.call<LiveAck>(
            "/api/v1/my/party-orders/$orderId/live-location",
            HttpMethod.Post,
            LiveInput(lat, lng, accuracyM),
        ).maxAccuracyM

    /**
     * **«ادفع الأجرة من محفظتي»** (قرارُ المالك ٢٠٢٦-١١-٢٨) — الأجرةُ كلُّها أو لا شيء، ومرّةً واحدة:
     * إعادةُ الإرسال تردّ البطاقةَ «مدفوعة» بلا خصمٍ ثانٍ.
     */
    suspend fun partyPayFee(orderId: String): PartyView =
        api.call("/api/v1/my/party-orders/$orderId/pay-fee", HttpMethod.Post, null)

    /** **«إيقاف»** — تُمحى نقطتُه. */
    suspend fun stopParty(orderId: String) {
        api.call<Ack>("/api/v1/my/party-orders/$orderId/live-location", HttpMethod.Delete, null)
    }

    suspend fun cancel(orderId: String) {
        api.call<Ack>(
            "/api/v1/orders/$orderId/cancel",
            HttpMethod.Post,
            mapOf("note" to ""),
        )
    }

    /**
     * **يُقيّم طلباً سُلّم — تقييمان لا واحد.**
     *
     * **نجومٌ للمنصّة ونجومٌ للسائق** (`orders/ratings.go`): الزبونُ لا
     * يعرف المتجرَ ولا يختاره، **فنجمةٌ تُنسب إليه بلا معنى** — لكنّه
     * يعرف من أوصل إليه.
     *
     * **و`driverStars` فارغةٌ حيث لا سائق** — والمحرّكُ يُلغيها أصلاً
     * إن لم يكن للطلب سائق.
     */
    suspend fun rate(orderId: String, platformStars: Int, driverStars: Int?) {
        api.call<Ack>(
            "/api/v1/orders/$orderId/rating",
            HttpMethod.Post,
            RateInput(platformStars, driverStars),
        )
    }

    /**
     * **ما قيّمه من قبل** — ومنه يُعرف على أيّ طلبٍ يُعرض زرُّ النجوم.
     *
     * **ولا `rated` في ردّ الطلبات** — فتُقرأ من هنا، **كما تقرؤها
     * الويب حرفا** (`orders/page.tsx`). **ونجومٌ مرّتين تُقرأ أنّ
     * الأولى لم تصل.**
     */
    suspend fun ratings(): RatingsPage = api.call("/api/v1/my/ratings")

    // ══════════════════════════════════════════════════════════════════
    // **ما يخصّه**
    // ══════════════════════════════════════════════════════════════════

    /**
     * **طلباتُه** — والجاري وحدَه إن طُلب.
     *
     * **ومهلةُ الإلغاء تصل مع كلّ طلب** (`cancel_seconds_left`): **زرٌّ
     * بلا مهلةٍ إمّا يظهر دائماً فيعتذر، أو لا يظهر أبداً فيُحبس صاحبُه
     * في طلبٍ لم يبدأ.**
     */
    suspend fun orders(openOnly: Boolean = false, page: Int = 1): MyOrdersPage =
        api.call("/api/v1/my/orders?open_only=$openOnly&page=$page&per_page=30")

    suspend fun order(id: String): MyOrder = api.call("/api/v1/my/orders/$id")

    /**
     * **أيحقّ له توصيلٌ مجانيٌّ الآن؟** (عرضُ التوصيل المجاني، ٢٠٢٦-١٠-٢٦)
     *
     * **وسقوطُ النداء «لا عرض»** — ولا يُوعَد بمجانٍ لا يُعرف.
     */
    suspend fun freeDelivery(): FreeDelivery =
        runCatching { api.call<FreeDelivery>("/api/v1/my/free-delivery") }.getOrDefault(FreeDelivery())

    /** **بطاقة رحّال غو وكرت اليوم** (٢٠٢٦-١١-٢٧) — وخطأٌ يعني لا بطاقة، لا شاشةَ معطّلة. */
    suspend fun stampCard(): com.rahalgo.shared.model.StampCard =
        runCatching { api.call<com.rahalgo.shared.model.StampCard>("/api/v1/my/stamp-card") }
            .getOrDefault(com.rahalgo.shared.model.StampCard())

    /** **مفضّلتُه** — أصنافٌ لا متاجر. */
    suspend fun favorites(): ItemsPage = api.call("/api/v1/my/favorites")

    /**
     * **يُضيف أو يحذف** — بابٌ واحدٌ يقلب الحال ويردّ ما صار.
     *
     * **والردُّ `favorite` لا `added`** (`discover_handlers.go`) —
     * **وكنتُ أقرأ الاسمَ الخطأ فيصل `false` أبدا**: القلبُ يُضغط،
     * والقيدُ يُكتب في القاعدة، **ولا يتغيّر شيءٌ في الشاشة.**
     */
    suspend fun toggleFavorite(itemId: String): Boolean =
        api.call<FavoriteResult>("/api/v1/my/favorites/$itemId", HttpMethod.Post).favorite

    /** **رمزُ دعوته ورابطُه وما ناله.** */
    suspend fun referral(): Referral = api.call("/api/v1/auth/referral")

    // ══════════════════════════════════════════════════════════════════
    // **جوائزُ رحّال غو** — مسابقةُ النقاط وأصنافُ الجوائز
    // ══════════════════════════════════════════════════════════════════

    /** **حالُه في مسابقة النقاط** — نقاطُه وترتيبُه وشروطُه ورصيدُ جوائزه، ولا شيءَ عن غيره. */
    suspend fun prizesMe(): PrizesMe = api.call("/api/v1/prizes/me")

    /** **أصنافُ الجوائز** — تُطلب من السلّة العاديّة بمعرّف متجرها. */
    suspend fun prizeItems(): PrizeItems = api.call("/api/v1/prizes/items")

    /** **«سجّل حضوري»** — مرّةً باليوم؛ ويردّ الحالَ بعده. */
    suspend fun prizeCheckIn(): PrizesMe = api.call("/api/v1/prizes/checkin", HttpMethod.Post)

    /** **«تابعنا»** بالأمانة — مرّةً في العمر لكلّ صفحة؛ ويردّ الحالَ بعده. */
    suspend fun prizeFollow(network: String): PrizesMe =
        api.call("/api/v1/prizes/follow", HttpMethod.Post, PrizeFollowInput(network))

    /**
     * **أسبابُ الشكوى لهذا الطلب** — مصنّفةٌ لا نصٌّ حرّ.
     *
     * **وتختلف بحال الطلب**: «لم أستلم طلبي» على طلبٍ لم يُسلَّم لغوٌ
     * — حالتُه تقول ذلك، **ومن سُئل عمّا نعرفه شكّ فيما نعرف.**
     */
    suspend fun complaintReasons(orderId: String): ReasonsPage =
        api.call("/api/v1/my/orders/$orderId/complaint-reasons")

    /** **يفتح شكوى** — ويردّ رقمَها ليُتابَع. */
    suspend fun complain(orderId: String, reason: String, note: String) {
        api.call<Ack>(
            "/api/v1/my/orders/$orderId/complaint",
            HttpMethod.Post,
            mapOf("reason" to reason, "note" to note),
        )
    }

    /** **يمسح طلباً منتهياً من سجلّه** (قرارُ المالك ٢٠٢٦-١٢-٠٧) — من عنده وحدَه، ولا استرجاع. */
    suspend fun hideOrder(orderId: String) {
        api.call<Ack>("/api/v1/my/orders/$orderId/hide", HttpMethod.Post)
    }

    /** **يمسح كلَّ طلباته المنتهية من سجلّه** — ويردّ عددَ ما مُسح. */
    suspend fun hideFinishedOrders(): Int =
        api.call<HiddenCount>("/api/v1/my/orders/hide-finished", HttpMethod.Post).hidden

    /** **شكاواه وأين وصلت** — ومن اشتكى ولم يرَ جواباً ظنّ شكواه ضاعت. */
    suspend fun tickets(): TicketsPage = api.call("/api/v1/my/tickets")

    /**
     * **سمعتُه — ومنها «بلاغاتٌ ضدّي» المُقنَّعة** (Batch 4، C2).
     *
     * **يردّ `complaints` بلا اسمِ مُبلِّغ** (خصومةٌ تُحقَّق، وكشفُ المُبلِّغ يفتح
     * باباً للردّ خارجَ المنصّة) — نفسُ نداءِ السائق والمتجر.
     */
    suspend fun reputation(): Reputation = api.call("/api/v1/me/reputation")

    /** **تذكرتي بردودها** — `CUST-SUP-013` (PRQ-2). */
    suspend fun myTicket(id: String): TicketDetail = api.call("/api/v1/my/tickets/$id")

    /** **أردّ على تذكرتي ما دامت مفتوحة** — `CUST-SUP-014` (PRQ-2). */
    suspend fun replyTicket(id: String, body: String): TicketDetail =
        api.call("/api/v1/my/tickets/$id/replies", HttpMethod.Post, mapOf("body" to body))
}

/** **سطرٌ في السلّة** — صنفٌ وعددُه. */
@Serializable
data class CartLine(
    @SerialName("menu_item_id") val menuItemId: String,
    val qty: Int,
    val note: String = "",
    /**
     * **ما اختاره من خيارات** — حجمٌ وإضافات.
     *
     * **والمحرّكُ يردّ الطلبَ كلَّه** إن نقص اختيارٌ من مجموعةٍ
     * إلزاميّة (`orders/service.go`) — **لا الصنفَ وحدَه.** **وكان
     * التطبيقُ لا يرسلها إطلاقاً**، فأيُّ صنفٍ بحجمٍ إلزاميٍّ يُسقط
     * سلّةً كاملةً برمزٍ لا يقول أيَّ صنفٍ هو.
     */
    @SerialName("option_ids") val optionIds: List<String> = emptyList(),
    /**
     * **عددُ كلِّ مشروب** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — `{"<option_id>": n}`.
     * **يُرسَل دائماً من التطبيق الجديد ولو فارغاً**: حضورُه يقول للمحرّك «المشروبُ
     * بعدده لا بعدد الصنف». و`null` (سلّةٌ قديمةٌ محفوظة) يُبقي السلوكَ القديم.
     */
    @SerialName("option_qty") val optionQty: Map<String, Int>? = null,
)

@Serializable
private data class QuoteInput(
    val items: List<CartLine>,
    val lat: Double,
    val lng: Double,
    val expected: ExpectedInput? = null,
)

/** **ما كان معروضاً** — أسعارُ الأسطر وأجورُ التوصيل. */
@Serializable
private data class ExpectedInput(
    val lines: Map<String, Long> = emptyMap(),
    @SerialName("delivery_fee") val deliveryFee: Long? = null,
)

@Suppress("UNCHECKED_CAST")
private fun toExpected(m: Map<String, Any>): ExpectedInput = ExpectedInput(
    lines = (m["lines"] as? Map<String, Long>).orEmpty(),
    deliveryFee = m["delivery_fee"] as? Long,
)

/**
 * **طلبٌ جديد.**
 *
 * **ولا `merchant_id` من الجهاز**: المحرّكُ يستنتجه من الأصناف —
 * **والمتاجرُ مخفيّةٌ عن الزبون أصلا.**
 */
@Serializable
data class NewOrder(
    val items: List<CartLine>,
    @SerialName("address_text") val addressText: String,
    val lat: Double,
    val lng: Double,
    /** `cash` أو `wallet`. */
    @SerialName("payment_method") val paymentMethod: String = "cash",
    /**
     * **شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩): `full` الكل · `delivery` التوصيل والباقي
     * كاش · `none` كاش. **والفارغُ مع `wallet` = «الكل»** (كما كان).
     */
    @SerialName("wallet_scope") val walletScope: String = "",
    @SerialName("promo_code") val promoCode: String = "",
    val notes: String = "",
    /** **الدفعُ بشام كاش عند الباب** — مع `none`/`delivery` فقط، ولا يُرسَل إلا إن كان صحيحاً. */
    @SerialName("pay_shamcash") val payShamcash: Boolean? = null,
    /** **إكرامية الكابتن** — من المحفظة وحدَها؛ وغيابُها (`null`) لا إكرامية. */
    val tip: Long? = null,
)

private val photoJson = kotlinx.serialization.json.Json { ignoreUnknownKeys = true }

/** **صورةٌ رُفعت للطلب الخاصّ** — المعرّفُ يُرسَل مع الطلب، والرابطُ موقَّعٌ للمعاينة. */
@Serializable
data class CustomPhoto(
    val id: String,
    val url: String = "",
    @SerialName("thumb_url") val thumbUrl: String = "",
)

@Serializable
data class NewCustom(
    /** **ما يريده بلفظه** — لا اختيارٌ من قائمة. */
    val request: String,
    @SerialName("address_text") val addressText: String,
    val lat: Double,
    val lng: Double,
    val notes: String = "",
    /**
     * **نقدٌ أو محفظة** (`CUST-CUSTOM-020`، §40.11، قرارُ المالك ٢٠٢٦-٠٨-٠٩).
     *
     * **المحرّكُ يقبل الاثنين للطلب الخاصّ** (`orders/custom.go`)، **وكان
     * الحقلُ غائباً فيقع كلُّ طلبٍ خاصٍّ نقداً** — فلا يختار صاحبُه المحفظةَ
     * ولو أرادها. **والخصمُ عند الاتّفاق لا عند الإنشاء** — فلا سعرَ يُفحَص
     * الآن، والحظرُ النقديُّ يحرسه المحرّك.
     */
    @SerialName("payment_method") val paymentMethod: String = "cash",
    /** **صورُ القائمة أو الغرض** (٢٠٢٦-١١-١١) — معرّفاتُ `uploadCustomPhoto`، ١–٣؛ وفارغٌ لا يُرسَل. */
    @SerialName("photo_ids") val photoIds: List<String>? = null,
    /** **أمانةٌ أم مشتريات** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — `amanah` بلا ثمنِ بضاعة. */
    @SerialName("custom_mode") val customMode: String = "purchase",
    /**
     * **موقعُ الأمانة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — الزبونُ يحدّده على الخريطة والسائقُ يراه
     * على خريطته. **في الأمانة وحدَها**، وفارغٌ لا يُرسَل (`explicitNulls = false`).
     */
    @SerialName("pickup_lat") val pickupLat: Double? = null,
    @SerialName("pickup_lng") val pickupLng: Double? = null,
    /**
     * **صاحبُ الأمانة ورقمُه** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — يلغي الخريطة: الزبونُ لا يعرف أين
     * الأمانة، **والسائقُ يتّصل بصاحبها.** إلزاميّان في الأمانة، وفارغان لا يُرسَلان.
     */
    @SerialName("holder_name") val holderName: String? = null,
    @SerialName("holder_phone") val holderPhone: String? = null,
    /** **«اطلب الموقع منه»** — طلبُ موقعٍ أُنشئ قبل الإرسال، فنقطتُه نقطةُ الاستلام الآن أو حين تصل. */
    @SerialName("location_request_id") val locationRequestId: String? = null,
    /** **«أبعت» أم «أستقبل»** (قرارُ المالك ٢٠٢٦-١١-١٩) — `send` · `receive`؛ وغيابُه «أستقبل». */
    @SerialName("amanah_direction") val amanahDirection: String? = null,
)

@Serializable
private data class HolderLocationInput(val phone: String)

/** **تأكيدُ عرض السعر** — الطريقةُ، والمبلغُ والنسخةُ اللذان رآهما الزبون. */
@Serializable
private data class ConfirmQuoteInput(
    @SerialName("payment_method") val paymentMethod: String,
    @SerialName("expected_total") val expectedTotal: Long,
    @SerialName("expected_quote_version") val expectedQuoteVersion: Long,
    /** **«الكل» أو «التوصيل والباقي كاش»** (٢٠٢٦-١١-٠٩) — والفارغُ مع `wallet` = «الكل». */
    @SerialName("wallet_scope") val walletScope: String = "",
    /** **إكرامية الكابتن** — وغيابُها = بلا تغيير. */
    val tip: Long? = null,
)

/** **تبديلُ الدفع من المحفظة** — النطاقُ والمجموعُ الذي رآه الزبون. */
@Serializable
private data class WalletScopeInput(
    @SerialName("wallet_scope") val walletScope: String,
    @SerialName("expected_total") val expectedTotal: Long,
    @SerialName("pay_shamcash") val payShamcash: Boolean? = null,
    /** **إكرامية الكابتن** — وغيابُها = بلا تغيير (والتحويلُ للنقد يحرّرها الخادم). */
    val tip: Long? = null,
)

@Serializable
data class ElsewhereInput(val elsewhere: Boolean)

@Serializable
data class OrderRef(
    val id: String = "",
    /**
     * ══════════════════════════════════════════════════════════════════
     * **رقمُ الطلب — واحدٌ يراه الجميع**
     * ══════════════════════════════════════════════════════════════════
     *
     * (شكوى المالك ٢٠٢٦-٠٨-١٨: «يجب أن يكون رقمُ الطلب مطابقاً لرقم
     *  الطلب الذي يظهر عند الزبون والسائق ولوحة الأدمن والمتجر
     *  والمندوب».)
     *
     * **وكان الحقلُ `code` — ولا وجودَ له في ردّ المحرّك**: `Order`
     * تحمل `number` ولا تحمل `code`. **فيُفكّ فارغاً** فتسقط الشاشةُ
     * إلى أوّل ستّة أحرفٍ من المعرّف — **رقمٌ لا يعرفه أحدٌ غيرُه.**
     *
     * **وحقلٌ لا وجودَ له لا يُسقط الفكّ** (`ignoreUnknownKeys` وقيمةٌ
     * افتراضيّة) — **فمرّ صامتاً حتّى شكا صاحبُه.**
     */
    val number: Long = 0,
    val status: String = "",
)

@Serializable
private data class FavoriteResult(val favorite: Boolean = false)

@Serializable
/**
 * **نجومٌ بلا كلمة.**
 *
 * **(قرارُ المالك ٢٠٢٦-٠٨-٣١:** «تقييمٌ بدون أيّ تعليقٍ بأيّ تطبيق».)
 *
 * **وحقلُ `comment` كان يُرسل ويُخزَّن ولا تعرضه شاشة** — **فيكتب فيه
 * الزبونُ شكواه ظانّاً أنّ أحداً يقرؤها.** وبابُ الشكوى غيرُه.
 *
 * **والحقلُ باقٍ في المحرّك** — لا يُرسل من هنا فيبقى فارغاً،
 * **وحذفُه من القاعدة قرارٌ لم يُطلب.**
 */
private data class RateInput(
    @SerialName("platform_stars") val platformStars: Int,
    @SerialName("driver_stars") val driverStars: Int?,
)

@Serializable
data class RatingsPage(val ratings: List<RatedOrder> = emptyList())

@Serializable
data class RatedOrder(
    @SerialName("order_id") val orderId: String = "",
    val rated: Boolean = false,
)

@Serializable
data class ReasonsPage(val reasons: List<ComplaintReason> = emptyList())

/**
 * **سببُ شكوى — رمزٌ لا نصّ.**
 *
 * **والمحرّكُ يرسل أشياءَ لا نصوصا** (`support/complaints.go`)، **وكنتُ
 * أقرأ نصوصا**: فيسقط التحويلُ وتصل القائمةُ فارغة — **فتبدو الشكوى
 * نصّاً حرّاً وهي أسبابٌ مصنّفةٌ لم تصل.**
 *
 * **والاسمُ العربيُّ في الجهاز** — المحرّكُ لا يعرف لغةَ من يقرأ.
 */
@Serializable
data class ComplaintReason(
    val code: String = "",
    /** **مَن يعنيه** — سائقٌ أو متجرٌ أو فراغٌ للمنصّة. **ويُشتقّ ولا يُسأل عنه.** */
    val against: String = "",
)

@Serializable
data class TicketsPage(val tickets: List<Ticket> = emptyList())

@Serializable
data class Ticket(
    val id: String = "",
    /**
     * **رقمُ الشكوى كما يعرفه المكتب** — «#511». (فحصُ القبول ٢٠٢٦-١٠-٠٣:
     * كانت تُعرض «#08d6f3» من معرّفها.)
     *
     * **والمحرّكُ يرسله منذ بُني** (`handleMyTickets`) — **والنموذجُ لم يقرأه.**
     */
    val number: Long = 0,
    /** **رقمُ الطلب إن كانت على طلب** — و`null` لشكوى بلا طلب. */
    @SerialName("order_number") val orderNumber: Long? = null,
    val subject: String = "",
    val reason: String = "",
    val status: String = "",
    @SerialName("order_code") val orderCode: String = "",
    @SerialName("created_at") val createdAt: String = "",
    val resolution: String = "",
)

/** **ردٌّ على تذكرة** — `CUST-SUP-013`/`014`.
 *
 * **و`mine` من الخادم لا من مقارنةِ معرّفات**: أهذا ردُّ صاحبِها أم ردُّ
 * المنصّة؟ يحسمه المحرّكُ، **فلا يُكشَف للعميل معرّفُ موظّفٍ ردّ.**
 */
@Serializable
data class TicketReply(
    val id: Long = 0,
    val body: String = "",
    val mine: Boolean = false,
    @SerialName("created_at") val createdAt: String = "",
)

/** **تذكرةٌ بتفصيلها وردودها.** */
@Serializable
data class TicketDetail(
    val id: String = "",
    val number: Long = 0,
    val subject: String = "",
    val status: String = "",
    val resolution: String = "",
    @SerialName("order_number") val orderNumber: Long? = null,
    @SerialName("created_at") val createdAt: String = "",
    val replies: List<TicketReply> = emptyList(),
)

/**
 * **ردُّ نقطة الموقع** — ومعه حدُّ الدقّة من اللوحة (قرارُ المالك ٢٠٢٦-١٠-١٦)، **فيرشّح
 * التطبيقُ قراءاتِه برقم اللوحة لا برقمٍ مكتوبٍ فيه** (`LiveSendFilter`). وفارغٌ: محرّكٌ أقدم.
 */
@Serializable
data class LiveAck(
    val saved: Boolean = false,
    @SerialName("max_accuracy_m") val maxAccuracyM: Int? = null,
)

/** **بطاقةُ الطرف الآخر** — كما يردّها المحرّك (`party_live.go`): لا أسماءَ كباتن، ولا مبالغ إلّا الأجرةَ ورصيدَه حين يدفعها هو. */
@Serializable
data class PartyView(
    @SerialName("order_id") val orderId: String = "",
    /** `amanah` · `delivery` · `order`. */
    val kind: String = "order",
    /** `dropoff` · `pickup` · `fetch`. */
    val role: String = "dropoff",
    @SerialName("sender_phone") val senderPhone: String = "",
    @SerialName("store_name") val storeName: String = "",
    val status: String = "",
    @SerialName("captain_assigned") val captainAssigned: Boolean = false,
    val code: String = "",
    /** فارغٌ: لم يجب · `yes` · `no`. */
    val answer: String = "",
    val shared: Boolean = false,
    val open: Boolean = false,
    /** **هو دافعُ الأجرة نقداً حيث يقف** ويقدر يدفعها من محفظته (قرارُ المالك ٢٠٢٦-١١-٢٨). */
    @SerialName("fee_payable") val feePayable: Boolean = false,
    /** **الأجرةُ وحدَها** — لا بضاعة. */
    val fee: Long = 0,
    /** **دفعها من محفظته.** */
    @SerialName("fee_paid") val feePaid: Boolean = false,
    /** **رصيدُه المتاح** — مع الخيار وحدَه. */
    @SerialName("wallet_balance") val walletBalance: Long = 0,
)

@Serializable
data class PartyOrdersPage(val orders: List<PartyView> = emptyList())

@Serializable
data class PartyAnswerInput(val answer: String)

/** **جسمُ نقطة الموقع المباشر** — كما يقرؤه المحرّك (`live_location.go`). */
@Serializable
data class LiveInput(
    val lat: Double,
    val lng: Double,
    @SerialName("accuracy_m") val accuracyM: Double? = null,
)

@Serializable
data class MyOrdersPage(
    val orders: List<MyOrder> = emptyList(),
    val total: Int = 0,
    val page: Int = 1,
)

/**
 * **طلبُ الزبون كما يراه هو.**
 *
 * **ولا اسمَ متجرٍ فيه** — يُنقّى في المحرّك (`redactAllForCustomer`)،
 * **وحقلٌ يصل الجهازَ يُقرأ.**
 */
@Serializable
data class MyOrder(
    val id: String = "",
    /**
     * **رقمُ الطلب كما يعرفه الجميع** — لا ستّةُ أحرفٍ من معرّفه.
     *
     * **والمحرّكُ يرسل `number` لا `code`** — **ورقمٌ لا يعرفه صاحبُه
     * ولا المكتبُ لا يُستعمل في شكوى.**
     */
    val number: Long = 0,
    val kind: String = "",
    val status: String = "",
    val subtotal: Long = 0,
    @SerialName("delivery_fee") val deliveryFee: Long = 0,
    /** **ما أسقطه عرضُ التوصيل المجاني** (٢٠٢٦-١٠-٢٦) — و`deliveryFee` بعده. */
    @SerialName("free_waived") val freeWaived: Long = 0,
    val discount: Long = 0,
    /** **ما غطّاه رصيدُ الجوائز** (جوائز رحّال غو) — و0 حين لا جائزةَ في الطلب. */
    @SerialName("prize_discount") val prizeDiscount: Long = 0,
    val total: Long = 0,
    /** **إكرامية الكابتن** — محجوزةٌ من المحفظة وليست من `total`؛ 0 = لا إكرامية. */
    val tip: Long = 0,
    @SerialName("payment_method") val paymentMethod: String = "",
    /**
     * **شو بيندفع من المحفظة** (قرارُ المالك ٢٠٢٦-١١-٠٩) — `none` · `full` · `delivery`. **وفارغٌ من
     * خادمٍ قديم** فيُقرأ من `paymentMethod` (`effectiveWalletScope`).
     */
    @SerialName("wallet_scope") val walletScope: String = "",
    @SerialName("address_text") val addressText: String = "",
    val notes: String = "",
    @SerialName("custom_request") val customRequest: String = "",
    /** **صورُ قائمة الزبون أو الغرض** (٢٠٢٦-١١-١١) — روابطُ موقَّعة، وفارغٌ من خادمٍ قديم. */
    @SerialName("custom_photos") val customPhotos: List<String> = emptyList(),
    // ── عرضُ سعر الطلب المخصَّص وتأكيدُه (Batch 2c) ──────────────────
    //
    // **`customGoodsAmount == null` تعني «لم يُتّفق بعد»** — فتُعرَض حالُ
    // الانتظار؛ وحين يصل العرضُ تُعرَض بطاقتُه ويُطلَب التأكيد. **والتأكيدُ
    // مربوطٌ بنسخةٍ**: `quoteConfirmedVersion == quoteVersion` تعني تأكيداً
    // حيّاً، وإلّا فالعرضُ تغيّر ويجب أن يُؤكَّد من جديد. **والمحجوزُ مالُه.**
    @SerialName("custom_goods_amount") val customGoodsAmount: Long? = null,
    /** **ثمنُ البضاعة بالدولار بالسنتات** — غيرُ فارغٍ ⇐ البضاعةُ دولار، و`total` أجرةُ التوصيل وحدها. */
    @SerialName("custom_goods_usd") val customGoodsUsd: Long? = null,
    /** **أمانةٌ أم مشتريات** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — اختيارُه عند الطلب. */
    @SerialName("custom_mode") val customMode: String = "purchase",
    /** **«أبعت» أم «أستقبل»** (قرارُ المالك ٢٠٢٦-١١-١٩) — بـ`send` الأجرةُ تُدفع عند الاستلام. */
    @SerialName("amanah_direction") val amanahDirection: String = "",
    /** **وُثّقت الأجرةُ والثمنُ بعد الشراء** — فيُوافَق على الأجرة الآن. */
    @SerialName("custom_goods_pending") val customGoodsPending: Boolean = false,
    @SerialName("custom_fee") val customFee: Long? = null,
    @SerialName("quote_version") val quoteVersion: Long = 0,
    @SerialName("quote_confirmed_at") val quoteConfirmedAt: String? = null,
    @SerialName("quote_confirmed_total") val quoteConfirmedTotal: Long? = null,
    @SerialName("quote_confirmed_version") val quoteConfirmedVersion: Long? = null,
    /** **رفض الزبونُ السعرَ الجديد** (قرارُ المالك ٢٠٢٦-١٠-١٥) — والمكتبُ يقرّر. */
    @SerialName("quote_rejected_at") val quoteRejectedAt: String? = null,
    /** **السائقُ طلب موقعك المباشر** (٢٠٢٦-١٠-٢١) — وقتٌ جديدٌ يعيد السؤال وإن رُفض من قبل. */
    @SerialName("live_requested_at") val liveRequestedAt: String? = null,
    /** **«موقعك الصح هون؟»** — البابُ الذي حفظه السائق، ويُقترَح نقطةً لعنوانه. */
    @SerialName("dropoff_suggest_lat") val dropoffSuggestLat: Double? = null,
    @SerialName("dropoff_suggest_lng") val dropoffSuggestLng: Double? = null,
    @SerialName("custom_reserved_amount") val customReservedAmount: Long = 0,
    @SerialName("created_at") val createdAt: String = "",
    @SerialName("delivered_at") val deliveredAt: String? = null,
    @SerialName("cancel_reason") val cancelReason: String = "",
    /** **ما بقي من مهلة الإلغاء** — و`-1` تعني «بلا مهلة». */
    @SerialName("cancel_seconds_left") val cancelSecondsLeft: Int = -1,
    /**
     * ══════════════════════════════════════════════════════════════════
     * **وما كان `*` في Go يكون `?` هنا — بلا استثناء**
     * ══════════════════════════════════════════════════════════════════
     *
     * **والافتراضُ لا يُنقذ**: `kotlinx` يستعمله حين **يغيب** الحقل،
     * **لا حين يصل `null`.**
     *
     * **وقِيس على الجوّال (٢٠٢٦-٠٨-١٥)**: اسمُ السائق يصل `null` قبل
     * الإسناد **فتسقط الشاشةُ كلُّها** — ولا يُقرأ طلبٌ واحد.
     */
    @SerialName("driver_name") val driverName: String? = null,
    /** **اسمُ المتجر عنوانُ بطاقة الطلب** (٢٠٢٦-١١-١١) — موجودٌ في ردّ المحرّك للزبون، وفارغٌ للخاصّ. */
    @SerialName("merchant_name") val merchantName: String = "",
    // **ولا هاتفَ سائقٍ هنا** — **ولا شعارَ متجر.**
    //
    // **كانا مُعلَنين ولا يُقرآن في موضع**: `driver_phone` يمنعه عقدُ
    // `P-1` عن الزبون، **والشعارُ يدلّ على المصدر** — «صورةٌ لمطعمٍ
    // يعرفه أهلُ الحيّ تُعرف قبل أن تُقرأ الكلمة».
    //
    // **وكان المحرّكُ يرسلهما فارغين** (`null`) **فصار لا يرسلهما**
    // (دورةُ ٤٦: الحمولةُ تُبنى بالسماح). **ونموذجٌ يُعلن ما لا يجوز
    // أن يصله بابٌ ينتظر أن يُفتح.**
    @SerialName("promo_code") val promoCode: String? = null,
    /** **ما في الطلب باختصار** — يرسله المحرّكُ نصّاً لا قائمة. */
    @SerialName("items_count") val itemsCount: Int = 0,
    @SerialName("items_preview") val itemsPreview: String = "",
    /**
     * **بنودُ الطلب للفاتورة** (٢٠٢٦-١٠-٣٠) — والمشروبُ بندٌ مستقلٌّ بعد صنفه
     * (`drink_for`). و`null` لطلبٍ بلا بنود (الخاص).
     */
    val items: List<MyOrderLine>? = null,
    @SerialName("wallet_paid") val walletPaid: Long = 0,
    @SerialName("cash_due") val cashDue: Long = 0,
    /** **الزبونُ اختار دفعَ `cashDue` بشام كاش عند الباب.** */
    @SerialName("pay_shamcash") val payShamcash: Boolean = false,
    /**
     * **مدّةُ التوصيل المتوقّعة بالدقائق** (`orders.delivery_estimate_min`) — وصفرٌ لا تقدير.
     * **حقلٌ مضافٌ بافتراضٍ آمن** (٢٠٢٦-١٠-٢٧) — خادمٌ لا يرسله لا يكسر شيئاً.
     */
    @SerialName("delivery_estimate_min") val deliveryEstimateMin: Int = 0,
    /** **زمنُ الطريق من المتجر إلى الباب بالثواني** — يُلتقط عند الاستلام، و`null` لم يُقَس. */
    @SerialName("to_door_eta_sec") val toDoorEtaSec: Int? = null,
    /**
     * ══════════════════════════════════════════════════════════════════
     * **مسارُه ومرحلتُه — يحسبهما المحرّكُ لا الشاشة**
     * ══════════════════════════════════════════════════════════════════
     *
     * (قرارُ المالك ٢٠٢٦-٠٨-١٢: «الأفضل يكون بشكلٍ مركزيّ، مو كلّ
     *  صفحةٍ تاخذ من مكانٍ مختلف».)
     *
     * **وأربعَ عشرةَ حالاً تُطوى في ستّ مراحل** — والطيُّ هو ما
     * يفترق بين الشاشات إن كُتب في كلٍّ منها. **وقد افترق فعلا**:
     * كتب التطبيقُ خمساً وأسقط **«وصل إليك»** (شهده المالك
     * ٢٠٢٦-٠٨-١٥).
     *
     * **والمفاتيحُ تصل بالإنجليزيّة** — المحرّكُ لا يعرف لغةَ من
     * يقرأ، **والترجمةُ وحدَها في الجهاز.**
     *
     * **و`stageAt = -1` تعني لا مسارَ له** — انتهى قبل أن يصل.
     */
    val stages: List<String> = emptyList(),
    @SerialName("stage_at") val stageAt: Int = -1,
    /** **أقسامُ طلبٍ من محلّين فأكثر** — غائبةٌ في الطلب العاديّ، ولا اسمَ متجرٍ فيها. */
    val sections: List<OrderSection>? = null,
)

/**
 * **النطاقُ الفعليّ للدفع من المحفظة** — `wallet_scope` إن أرسله الخادم، وإلّا من الطريقة
 * (خادمٌ قديم): `wallet` = «الكل»، وغيرُه كاش.
 */
val MyOrder.effectiveWalletScope: String
    get() = walletScope.ifEmpty { if (paymentMethod == "wallet") "full" else "none" }

/** **قسمٌ من طلبٍ متعدّد المحلّات** — رقمٌ وحالةٌ وبنود، بلا اسم متجر. */
@Serializable
data class OrderSection(
    val seq: Int = 0,
    val status: String = "",
    val items: List<OrderSectionItem> = emptyList(),
)

@Serializable
data class OrderSectionItem(
    val name: String = "",
    val qty: Int = 1,
)

/**
 * **بندٌ في طلب الزبون** — صنفٌ أو مشروبٌ طُلب معه.
 *
 * **و`drinkFor` يعني «مشروبٌ لبند كذا»**: اسمُه وسعرُه وعددُه، بلا صنفٍ في القائمة.
 * وطلبٌ قديمٌ مشروبُه داخل خيارات الصنف، فيُعرض كما كان.
 */
@Serializable
data class MyOrderLine(
    val id: String = "",
    @SerialName("menu_item_id") val menuItemId: String? = null,
    val name: String = "",
    @SerialName("unit_price") val unitPrice: Long = 0,
    val qty: Int = 0,
    val note: String = "",
    val options: List<MyOrderOption>? = null,
    @SerialName("drink_for") val drinkFor: String? = null,
    @SerialName("drink_option_id") val drinkOptionId: String? = null,
    /** **رجّعه الزبونُ بعد الاستلام** (٢٠٢٦-١١-٠٣) — سعرُه صفر، **ولا يُعاد طلبُه.** */
    val returned: Boolean = false,
    /** **صورةُ الصنف لحظةَ الطلب** (٢٠٢٦-١١-١٢) — وفارغةٌ لطلبٍ قديم. */
    @SerialName("image_url") val imageUrl: String? = null,
    @SerialName("image_thumb_url") val imageThumbUrl: String? = null,
)

/** **خيارٌ كما حُفظ مع البند** — لقطةٌ لا قراءةٌ لاحقة. */
@Serializable
data class MyOrderOption(
    val id: String? = null,
    val group: String = "",
    val name: String = "",
    @SerialName("price_delta") val priceDelta: Long = 0,
)

/** **ما يُرسَل لمعاينة الخصم.** */
@Serializable
data class PromoInput(
    val code: String,
    val subtotal: Long,
    @SerialName("delivery_fee") val deliveryFee: Long,
    /** **ما كان معروضاً من خصم** — **وغيابُه يعني لا مقارنة.** */
    @SerialName("expected_discount") val expectedDiscount: Long? = null,
)

/**
 * **أثرُ الكود** — أصالحٌ هو وكم يخصم.
 *
 * **و`deliveryFee` تعود فيه** — **وكودٌ يُلغي أجرةَ التوصيل يخصم صفراً
 * من الإجماليّ ويُصفّر الأجرة**، فلو قُرئ الخصمُ وحدَه لَبدا بلا أثر.
 */
@Serializable
data class PromoPreview(
    val valid: Boolean = false,
    val discount: Long = 0,
    @SerialName("delivery_fee") val deliveryFee: Long = 0,
    /** **أسقط الخصمُ أو تبدّل؟** (`PR`، ٢٠٢٦-٠٩-١٥). */
    val changes: List<com.rahalgo.shared.model.CartChange> = emptyList(),
    /**
     * **رمزُ الرفض** — هو نفسُه الذي يردّه الطلب (قرارُ المالك ٢٠٢٦-١٠-١٥)، و`minOrder`
     * الحدُّ الأدنى مع `promo_min_order`.
     */
    val reason: String = "",
    @SerialName("min_order") val minOrder: Long = 0,
    /** **نوعُ الكود وما أُعفي من التوصيل** — فالتوصيلُ المجانيّ يُقال باسمه لا «خصم ٠». */
    val kind: String = "",
    @SerialName("delivery_waived") val deliveryWaived: Long = 0,
)

/** **ما يُرسَل لتسجيل نيّةِ التوسّع.** */
@Serializable
data class DemandInput(
    val lat: Double,
    val lng: Double,
    val kind: String,
    @SerialName("address_text") val addressText: String,
)

/** **نقطةٌ وحدَها** — لإلغاء الاشتراك. */
@Serializable
data class PointInput(val lat: Double, val lng: Double)

/** **ما يردّه الخادمُ بعد التسجيل.** */
@Serializable
data class DemandResult(
    val kind: String = "",
    /** `created` أو `already_registered` — **ولا عطبَ على ضغطةٍ مكرّرة.** */
    val outcome: String = "",
    val requests: Int = 0,
    val reason: String = "",
)

/** **وحالُ الاشتراك بعد الإلغاء.** */
@Serializable
data class DemandCancel(val active: Boolean = false)

/** **أهليّتُه لعرض التوصيل المجاني بنوع الطلب** — و`maxFee` سقفُ ما يُسقَط. */
@Serializable
data class FreeDelivery(
    val standard: Boolean = false,
    val purchase: Boolean = false,
    val amanah: Boolean = false,
    @SerialName("max_fee") val maxFee: Long? = null,
    @SerialName("ends_at") val endsAt: String? = null,
) {
    val any: Boolean get() = standard || purchase || amanah

    /** **أهو مجانيٌّ لهذا النوع من الطلب الخاصّ؟** */
    fun customOn(mode: String): Boolean = if (mode == "amanah") amanah else purchase

    /** **ما يُسقَط من أجرةٍ معلومة** — صفرٌ إن لم يحقّ. */
    fun waiveFor(mode: String, fee: Long): Long =
        if (customOn(mode)) minOf(fee, maxFee ?: fee).coerceAtLeast(0) else 0L
}


@Serializable
data class ShamcashInfo(
    @SerialName("topup_enabled") val topupEnabled: Boolean = false,
    @SerialName("pay_on_delivery_enabled") val payOnDeliveryEnabled: Boolean = false,
    @SerialName("min_topup") val minTopup: Long = 0,
    @SerialName("account_name") val accountName: String = "",
    @SerialName("account_number") val accountNumber: String = "",
    @SerialName("qr_url") val qrUrl: String? = null,
)

@Serializable
data class ShamcashRequest(
    val id: String = "",
    val amount: Long = 0,
    @SerialName("txn_ref") val txnRef: String = "",
    val status: String = "",
    @SerialName("reject_reason") val rejectReason: String? = null,
    @SerialName("created_at") val createdAt: String = "",
)

@Serializable
data class ShamcashOverview(
    val info: ShamcashInfo = ShamcashInfo(),
    val requests: List<ShamcashRequest> = emptyList(),
)

@Serializable
data class ShamcashTopupReply(val request: ShamcashRequest = ShamcashRequest())

@Serializable
private data class ShamcashTopupInput(
    val amount: Long,
    @SerialName("txn_ref") val txnRef: String,
    @SerialName("receipt_id") val receiptId: String? = null,
    @SerialName("as") val asRole: String? = null,
)

/** **حالُ السلّة للتذكير** — انظر `reportCartState`. */
@Serializable
data class CartStateInput(
    @SerialName("merchant_id") val merchantId: String,
    @SerialName("items_count") val itemsCount: Int,
    val signature: String,
)

/** **أجرةُ الطلب الخاصّ عند نقطةٍ بعينها** — `adminDefined` أحدّدتها المنصّة، و`zone` أجرةُ منطقة. */
@Serializable
data class CustomFeeQuote(
    val source: String = "driver_defined",
    @SerialName("admin_defined") val adminDefined: Boolean = false,
    val fee: Long = 0,
    val zone: Boolean = false,
)

@Serializable
data class HiddenCount(val hidden: Int = 0)
