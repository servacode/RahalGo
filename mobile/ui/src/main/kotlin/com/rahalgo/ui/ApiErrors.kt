package com.rahalgo.ui

import android.content.Context
import android.util.Log
import com.rahalgo.shared.net.ApiClient
import io.ktor.client.network.sockets.SocketTimeoutException
import io.ktor.client.plugins.HttpRequestTimeoutException
import java.io.IOException

/**
 * ══════════════════════════════════════════════════════════════════════
 * **رموزُ المحرّك بعربيّة — خريطةٌ واحدةٌ لا سبع**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قاعدةُ المالك ٢٠٢٦-٠٨-١٣: «ركّز جيّداً على المركزيّة بكلّ شيء».)
 *
 * # العطبُ الذي كشفه الجرد
 *
 * **كانت سبعُ خرائطَ في سبعة نماذج**، وكلٌّ تعرف رموزَ شاشتها وحدَها.
 * **ورمزٌ يخرج من نقطةٍ تناديها شاشتان يُترجَم في واحدةٍ ويُعرض خامّاً
 * في الأخرى.**
 *
 * **وقيس على الجهاز**: `whatsapp_required` مترجَمٌ في «حسابي»
 * **والمحرّكُ يردّه من `driver/shift`** — أي من مفتاح الورديّة في
 * «لوحتي». **فمن حاول فتحَ دوامه بلا توثيقٍ قرأ `whatsapp_required`
 * بالإنكليزيّة** ولم يعرف ما يفعل.
 *
 * # ولماذا خريطةٌ واحدة
 *
 * **الرمزُ ملكُ المحرّك لا ملكُ الشاشة** — ومعناه واحدٌ حيثما خرج.
 * **وسبعُ خرائطَ تعني أنّ إضافةَ رمزٍ في المحرّك تحتاج سبعَ إضافات**،
 * فتُنسى ستّ.
 *
 * # وما يبقى للشاشة
 *
 * **رمزٌ عامٌّ يعني في شاشةٍ شيئاً وفي أخرى غيرَه** — `validation` في
 * المحفظة «مبلغٌ غير صالح»، وفي غيرها «حقلٌ ناقص». **فتُمرَّر
 * استثناءاتُها وحدَها** (`extra`)، ويبقى الباقي مركزيّا.
 *
 * # والمجهولُ رسالةٌ عامّةٌ ويُبلَّغ عنه
 *
 * **كان يُعرض برمزه ليُرى ويُبلَّغ** — **وكان يُقرأ لاتينيّةً على شاشةٍ
 * عربيّة.** (قرارُ المالك، دورةُ ٤٢.)
 *
 * **ولا يُبتلع**: `Crash.soft` يرفعه كما كان — **فالبلاغُ باقٍ
 * والمستخدمُ لا يُطالَب بقراءة رمزٍ ليخدمنا.**
 */
fun apiError(
    context: Context,
    e: Throwable,
    extra: Map<String, Int> = emptyMap(),
): String {
    // **ووسمٌ واحدٌ لا وسمٌ لكلّ شاشة** — أثرُ الاستدعاء في السجلّ يقول
    // من نادى، **ووسمٌ عربيٌّ يُمرَّر وسيطاً يقع خارج نداء السجلّ**
    // فيشكو منه حارسُ النصوص بحقّ: نصٌّ عربيٌّ في شيفرة.
    // ══════════════════════════════════════════════════════════════════
    // **وحالٌ متوقَّعةٌ ليست عطباً يُسجَّل بأثره** (`B9`، ٢٠٢٦-٠٩-١٦)
    // ══════════════════════════════════════════════════════════════════
    //
    // **وقِيس على المحاكي**: **فتحةُ ضيفٍ واحدةٌ تكتب ثلاثةَ أخطاءٍ
    // بأثرِ نداءٍ كاملٍ لكلٍّ منها** — **و`not_signed_in` حارسُنا نحن**
    // (لا ردُّ خادم): **يمنع رحلةَ شبكةٍ لا معنى لها.**
    //
    // **وأثرُ نداءٍ كاملٌ في الإقلاع كلفةُ معالجٍ ونصٍّ** — **ويغرق
    // السجلَّ فيخفي عطباً حقيقيّاً بجانبه.**
    if (e is ApiClient.ApiException && e.body.code == "not_signed_in") {
        Log.d("RahalGo/خطأ", "بابٌ مصادَقٌ نُودي بلا جلسة")
    } else {
        Log.e("RahalGo/خطأ", "فشل نداء", e)
    }
    if (e !is ApiClient.ApiException) {
        return when (e) {
            is IOException, is HttpRequestTimeoutException, is SocketTimeoutException ->
                context.getString(R.string.err_network)
            // ══════════════════════════════════════════════════════
            // **ولا يُطبَع اسمُ صنفٍ برمجيٍّ على شاشة** (`AB-24`)
            // ══════════════════════════════════════════════════════
            //
            // **وكان يُلحَق `e.javaClass.simpleName`** — **فقُرئ على
            // الشاشة**: «تعذّر إتمام الطلب
            // (NoTransformationFoundException)» — **وقِيس على المحاكي
            // ٢٠٢٦-٠٩-١٦** حين ردّ الخادمُ جسماً غيرَ JSON.
            //
            // **واسمُ الصنف لا يقول لصاحبه ما يفعل** — **ويقول لغيره
            // ما نستعمله.** **فيبقى في السجلّ** (`Log.e` أعلاه فيه
            // الأثرُ كاملاً) **ويُرفَع عن الشاشة.**
            else -> context.getString(R.string.err_unexpected)
        }
    }
    val code = e.body.code
    // ══════════════════════════════════════════════════════════════════
    // **وخطأُ الخادم يُسجَّل وإن لم يُسقط التطبيق**
    // ══════════════════════════════════════════════════════════════════
    //
    // **خمسمئةٌ تُعرض للسائق جملةً مهذّبةً وتمضي** — فيعيد الفعلَ ويعيد،
    // **ولا يعلم أحدٌ أنّ باباً في الخادم مكسور.**
    //
    // **ورمزٌ لا ترجمةَ له كذلك**: يُعرض خامّاً على شاشةٍ عربيّة — **وقد
    // وقع فعلاً** (`whatsapp_required`)، ولم يُكتشف إلّا بجردٍ يدويّ.
    // ══════════════════════════════════════════════════════════════════
    // **وبابٌ لم يُفتح بعد ليس عطباً** (٢٠٢٦-٠٩-١٣)
    // ══════════════════════════════════════════════════════════════════
    //
    // **و٥٠٣ تُقرأ عطبَ خادمٍ فتُسجَّل حادثةً** — **ووضعُ الإطلاق حالٌ
    // مقصودةٌ يضبطها المالك، لا انكسارٌ يُبلَّغ عنه.** **ولو سُجِّل
    // لَغرِق السجلُّ بمئاتٍ يوميّاً فيُفقَد فيه ما يعني شيئاً.**
    // ══════════════════════════════════════════════════════════════════
    // **وإغلاقُ الاستقبال ليس عطباً كذلك** (`PH`، ٢٠٢٦-٠٩-١٤)
    // ══════════════════════════════════════════════════════════════════
    //
    // **وهما حالان يضبطهما المالك**: إيقافٌ مؤقّتٌ ودوامٌ انتهى —
    // **ولا يُسجَّلان حادثةً كما لا يُسجَّل بابُ الإطلاق.**
    //
    // **ونصُّ المالك يغلب نصَّ التطبيق** — والمفتاحُ `notice` عينُه.
    //
    // **وموعدُ العودة يُقرأ من الخادم ويُنسَّق هنا** — **والأهليّةُ
    // قُضيت هناك**: **هذا عرضٌ لا حكم.**
    if (code == "temporarily_unavailable" || code == "platform_closed_now" ||
        code == "zone_closed_now"
    ) {
        val base = serverNotice(e.body.details)
            ?: context.getString(resolveErrorRes(code, e.body.messageKey, extra))
        val back = backAtText(e.body.details["next_available_at"])
        return if (back == null) base
        else context.getString(R.string.err_back_at, base, back)
    }
    // **والنصُّ الطويلُ يُقال بحدّه** (فحصُ القبول ٢٠٢٦-١٠-٠٣) — «اختصر»
    // بلا رقمٍ لا يعرف صاحبُها كم يحذف.
    if (code == "text_too_long") {
        val max = e.body.details["max"].orEmpty().trim()
        return if (max.isEmpty()) context.getString(R.string.err_text_too_long)
        else context.getString(R.string.err_text_too_long_max, max)
    }
    // ══════════════════════════════════════════════════════════════════
    // **ونصُّ الخادم يغلب نصَّ الحزمة — لكلّ رمزٍ لا لبعضها**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-١٠-٠٥.) **كان `notice` يُقرأ في أربعة رموزٍ
    // وحدَها** — **والمحرّكُ صار يرسله مع `out_of_zone` و`coverage_unavailable`
    // و`merchant_closed` و`item_unavailable`.** ونصٌّ في حزمةٍ لا يُصحَّح
    // إلّا بنشرٍ في المتجر، **ونصُّ الخادم يُبدَّل من اللوحة.**
    //
    // **وفارغُه يقع على نصّ الرمز** كما كان (`launch_closed` منها).
    // **والخمسمئةُ تُبلَّغ وإن حملت نصّاً** — نصٌّ مهذّبٌ لا يُخفي باباً مكسورا.
    serverNotice(e.body.details)?.let { notice ->
        if (e.status >= 500) Crash.soft(e, "api " + e.status + " " + code)
        return notice
    }
    if (code == "launch_closed") return context.getString(R.string.err_launch_closed)
    // **وأرقامٌ يقولها الخادمُ في التفصيل** — «أنت بعيد عن الزبون (320 م)».
    if (code !in extra) {
        detailedErrorText(context, code, e.body.details)?.let { return it }
    }
    if (e.status >= 500 || (code !in CODES && code !in extra && code.isNotEmpty())) {
        Crash.soft(e, "api " + e.status + " " + code)
    }
    return context.getString(errorResFor(e.status, code, e.body.messageKey, extra))
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **الخطأُ بأرقامه — لا «خارج الحدود» وحدَها** (قرارُ المالك ٢٠٢٦-١٠-٠٣ مساءً)
 * ══════════════════════════════════════════════════════════════════════
 *
 * «منع — مع تنبيهٍ للسائق»: **سائقٌ يُقال له «بعيد» ولا يُقال كم** لا يعرف كم يمشي،
 * **ومن يُقال له «خارج الحدود» ولا يُقال أيُّها** يجرّب رقماً بعد رقم.
 * فالأرقامُ من تفصيل الخادم نصّاً، **وغيابُها يقع على نصّ الرمز العامّ.**
 */
fun detailedErrorText(context: Context, code: String, details: Map<String, String>): String? {
    val res = detailedErrorRes(code, details) ?: return null
    return context.getString(res.first, *res.second.toTypedArray())
}

/**
 * **نصُّ الخادم لهذا الخطأ** — `details.notice` مشذَّباً، و`null` إن غاب أو فرغ.
 *
 * **دالّةٌ صافيةٌ بلا سياق** — فتُقاس بلا جهاز. انظر `apiError`.
 */
fun serverNotice(details: Map<String, String>): String? =
    details["notice"]?.trim()?.takeIf { it.isNotEmpty() }

/** **دالّةٌ صافيةٌ بلا سياق** — النصُّ ووسائطُه، فتُقاس بلا جهاز. */
fun detailedErrorRes(code: String, details: Map<String, String>): Pair<Int, List<String>>? = when (code) {
    "proof_too_far" -> details["distance_m"]?.toLongOrNull()?.let {
        R.string.err_proof_too_far_m to listOf(dist(it.toDouble()))
    }
    "custom_fee_out_of_range" -> {
        val lo = details["min"]?.toLongOrNull()
        val hi = details["max"]?.toLongOrNull()
        if (lo != null && hi != null) R.string.err_custom_fee_between to listOf(money(lo), money(hi)) else null
    }
    "custom_goods_too_high" -> details["max"]?.toLongOrNull()?.let {
        R.string.err_custom_goods_max to listOf(money(it))
    }
    // **وسقفُ الثمن بالدولار بالدولار لا بالسنتات** (٢٠٢٦-١١-٠٩) — «الحد 1000$».
    "custom_goods_usd_too_high" -> details["max"]?.toLongOrNull()?.let {
        R.string.err_custom_goods_usd_max to listOf(it.toString() + "$")
    }
    // **وسقفُ تعديل الكابتن يقول نسبتَه** (قرارُ المالك ٢٠٢٦-١١-٠٦).
    "price_request_too_far" -> details["max_percent"]?.toLongOrNull()?.let {
        R.string.err_price_request_too_far_pct to listOf(it.toString())
    }
    // **والكودُ يقول حدَّه** (قرارُ المالك ٢٠٢٦-١٠-١٥) — «بيشتغل على طلب من X وأكتر».
    "promo_min_order" -> details["min_order"]?.toLongOrNull()?.takeIf { it > 0 }?.let {
        R.string.err_promo_min_order_x to listOf(money(it))
    }
    // **ورقمُ الأمين المربوطُ يقول بأيّ صنفٍ ارتبط** (٢٠٢٦-١١-٠٤).
    "external_code_taken" -> details["name"]?.trim()?.takeIf { it.isNotEmpty() }?.let {
        R.string.err_external_code_taken_name to listOf(it)
    }
    // **وعرضُ المنصّة يقول إلى متى** — «في عرض من رحّال غو على هالصنف لحد {date}».
    "offer_platform_live" -> details["until"]?.trim()?.takeIf { it.isNotEmpty() }?.let {
        R.string.err_offer_platform_live_until to listOf(it)
    }
    else -> null
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **سببُ رفض كود الخصم بعربيّته — من رمز المعاينة** (قرارُ المالك ٢٠٢٦-١٠-١٥)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **كانت السلّةُ تقول «الكود غير صالح أو منتهي» لكلّ رفض** — فمن طلب بأقلّ من الحدّ
 * لا يعرف أنّ طلباً أكبرَ يُصلحه. **والمعاينةُ تردّ رمزَ الطلب نفسَه** (`reason`)،
 * **ونصُّه هنا في الخريطة الواحدة** لا في الشاشة.
 */
fun promoReasonText(context: Context, reason: String, minOrder: Long): String {
    val details = if (minOrder > 0) mapOf("min_order" to minOrder.toString()) else emptyMap()
    detailedErrorRes(reason, details)?.let { (res, args) ->
        return context.getString(res, *args.toTypedArray())
    }
    return context.getString(promoReasonRes(reason))
}

/** **دالّةٌ صافية** — نصُّ الرمز، والمجهولُ «الكود غير موجود». */
fun promoReasonRes(reason: String): Int = CODES[reason]?.takeIf { reason.startsWith("promo_") || reason == "invalid_promo" }
    ?: R.string.err_invalid_promo

/**
 * **خطأُ الخادم يُقال خطأَ خادمٍ لا «تعذّر الاتصال»** — `OFFER-EXP`، ٢٠٢٦-٠٩-٣٠.
 *
 * **رآه المالك**: عرضٌ بمبلغٍ ثابتٍ ردَّه المحرّكُ بـ٥٠٠، **والهاتفُ قال
 * «تعذّر الاتصال» والشبكةُ سليمة** — «لازم يكون في سبب واضح مفهوم».
 * **ورسالةٌ تقول «اتصال» تُرسل صاحبَها يفحص شبكتَه** وهي ليست العطب.
 *
 * **فانقطاعُ الشبكة وحدَه يقول «اتصال»** (`err_network`)، **والخمسمئة
 * تقول «المنصّة لا اتّصالك»**، **والمجهولُ «تعذّر إتمام العملية».**
 */
fun errorResFor(
    status: Int,
    code: String,
    messageKey: String = "",
    extra: Map<String, Int> = emptyMap(),
): Int {
    val res = resolveErrorRes(code, messageKey, extra)
    // **ورمزٌ له نصُّه يبقى بنصّه** ولو كان ٥٠٣ (`auth_unavailable`) —
    // **والعامُّ وحدَه يصير «خطأ المنصّة».**
    if (status >= 500 && res == R.string.err_internal) return R.string.err_server
    return res
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **مفتاحُ الرسالة قارئٌ له — والمجهولُ لا يُعرض خامّاً** — `XG-45`
 * ══════════════════════════════════════════════════════════════════════
 *
 * # ما كان يقع
 *
 * **الخريطةُ تعرف الرمزَ ولا تعرف مفتاحَ الرسالة**، **ورمزٌ لا ترجمةَ
 * له كان يُعرض كما هو**: `auth_unavailable` لاتينيّةً على شاشةٍ
 * عربيّة. **وقِيس: خمسةَ عشرَ رمزاً يبلغ الهاتفَ بلا نصّ.**
 *
 * # والترتيبُ ثلاثةٌ لا واحد
 *
 *	١ استثناءُ الشاشة  — `validation` في المحفظة غيرُها في نموذج
 *	٢ رمزُ المحرّك     — `code`
 *	٣ مفتاحُ رسالته    — `errors.x` ثمّ ذيلُه
 *
 * **والثالثُ وُلد هنا**: **المحرّكُ يرسل الاثنين**، ولو تبدّل رمزٌ
 * وبقي مفتاحُه لَبقي النصُّ يصل.
 *
 * # والمجهولُ رسالةٌ عامّةٌ لا رمزٌ خام
 *
 * **وكان يُعرض برمزه ليُبلَّغ عنه** — **والبلاغُ باقٍ في `Crash.soft`
 * أعلاه**، **والمستخدمُ لا يُطالَب بقراءة لاتينيّةٍ ليخدمنا.**
 *
 * **ودالّةٌ صافيةٌ بلا سياق** — **فتُقاس على المُفسِّر بلا جهاز.**
 */
fun resolveErrorRes(
    code: String,
    messageKey: String = "",
    extra: Map<String, Int> = emptyMap(),
): Int {
    extra[code]?.let { return it }
    CODES[code]?.let { return it }
    if (messageKey.isNotEmpty()) {
        val tail = messageKey.substringAfterLast('.')
        extra[tail]?.let { return it }
        CODES[tail]?.let { return it }
    }
    return R.string.err_internal
}

/**
 * **كلُّ رمزٍ يمكن أن يصل هذا التطبيق.**
 *
 * **ومصدرُها المحرّكُ لا الشاشة** — `httpx.NewError(...)` في الأبواب
 * التي يناديها السائق.
 */
private val CODES: Map<String, Int> = mapOf(
    // ── الجلسة والصلاحيّة ──────────────────────────────────────────────
    "unauthorized" to R.string.err_invalid_refresh,
    // **ومن لم يدخل قطّ لا «انتهت جلستُه»** — يُقال له إنّ هذا يحتاج
    // حسابا. (قِيس ٢٠٢٦-٠٨-١٤.)
    "not_signed_in" to R.string.err_not_signed_in,
    "invalid_refresh" to R.string.err_invalid_refresh,
    // **ودخولٌ من جهازٍ آخر يُقال بصريحه** (Obs 3) — لا «انتهت جلستُك» العامّة.
    "session_superseded" to R.string.err_session_superseded,
    "session_password_changed" to R.string.err_session_password_changed,
    "session_phone_changed" to R.string.err_session_phone_changed,
    "session_admin_logout" to R.string.err_session_admin_logout,
    "session_blocked" to R.string.err_session_blocked,
    // **موظّفو المتجر** (٢٠٢٦-١٠-٢٠).
    "session_staff_removed" to R.string.err_session_staff_removed,
    "staff_not_allowed" to R.string.err_staff_not_allowed,
    "staff_limit" to R.string.err_staff_limit,
    "staff_phone_taken" to R.string.err_staff_phone_taken,
    "merchant_has_orders" to R.string.err_merchant_has_orders,
    // ══════════════════════════════════════════════════════════════════
    // **و«ممنوع» لا تعني «لستَ سائقا»**
    // ══════════════════════════════════════════════════════════════════
    //
    // **كانت `forbidden` تُترجَم «هذا الحسابُ ليس حساب سائق»** — وهذا
    // المعجمُ تقرؤه التطبيقاتُ الثلاثة. **فقرأها المندوبُ وهو يرفع صورةَ
    // صنفٍ لعميله** (قِيس على الجهاز ٢٠٢٦-٠٨-١٨).
    //
    // **ورسالةٌ تقول شيئاً غيرَ ما وقع أسوأُ من رسالةٍ عامّة**: تُرسل
    // صاحبَها يبحث في حسابه عن عطبٍ ليس فيه.
    "forbidden" to R.string.err_forbidden,
    "user_blocked" to R.string.err_user_blocked,
    // **رقمٌ له متجرٌ قائم** — لا يُفتح عليه حسابٌ ثانٍ (قرارُ المالك ٢٠٢٦-١٠-١٣).
    "phone_has_store" to R.string.err_phone_has_store,
    // **حسابٌ بلا صفةِ هذا التطبيق** — يُرفض دخولُه (قرارُ المالك ٢٠٢٦-١٠-٠١).
    "not_merchant_account" to R.string.err_not_merchant_account,
    "not_rep_account" to R.string.err_not_rep_account,
    // **بابُ الرمز مطفأٌ من اللوحة** — يدخل بكلمته (٢٠٢٦-١٠-١٧).
    "otp_login_disabled" to R.string.err_otp_login_disabled,
    "not_driver_account" to R.string.err_not_driver_account,
    "no_account" to R.string.err_no_account,
    "user_suspended" to R.string.err_user_suspended,
    "internal" to R.string.err_internal,
    // **تعذّر بناءُ حمولةٍ آمنة** — والخادمُ يسقط مغلقاً بدل أن
    // يُرسل ما لا يجوز. **ونصُّه نصُّ العطب**: لا شيءَ يفعله صاحبُ
    // الجهاز، **ووصفُ داخلِنا يُقلق ولا يُفيد.**
    "payload_unsafe" to R.string.err_internal,
    "too_many_requests" to R.string.err_rate_limited,
    "rate_limited" to R.string.err_rate_limited,
    // **ما يضيفه السائقُ للخريطة، و«موقعك الصح هون؟»** (قرارات المالك ٢٠٢٦-١٠-٢١).
    "entrance_not_delivered" to R.string.err_entrance_not_delivered,
    "entrance_too_far" to R.string.err_entrance_too_far,
    "door_report_pending" to R.string.err_door_report_pending,
    "closure_reason" to R.string.err_validation,
    "landmark_name" to R.string.err_landmark_name,
    "landmark_kind" to R.string.err_landmark_kind,
    // **«موجود من قبل»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — والخادمُ يقول ما هو وكم بقي في `notice`،
    // **وهذا نصُّه إن غاب.**
    "landmark_exists" to R.string.err_landmark_exists,
    "no_dropoff_suggestion" to R.string.err_no_dropoff_suggestion,
    "live_request_too_soon" to R.string.err_rate_limited,
    "live_request_limit" to R.string.err_rate_limited,
    // **«اطلب الموقع من المستلم»** (٢٠٢٦-١٠-٢٩) — وتطبيقُ المتجر يقولها بنصّه الأدقّ.
    "location_request_too_soon" to R.string.err_rate_limited,
    "location_request_limit" to R.string.err_rate_limited,
    // **الأمانة: صاحبُها ورقمُه وطلبُ موقعه** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
    "amanah_holder_required" to R.string.err_amanah_holder_required,
    "location_request_invalid" to R.string.err_location_request_invalid,
    // **الطرفُ الآخر ما وافق بعد** (قرارُ المالك ٢٠٢٦-١١-٢٨).
    "party_not_consented" to R.string.err_party_not_consented,
    "party_fee_not_payable" to R.string.err_party_fee_not_payable,
    "party_fee_already_paid" to R.string.err_party_fee_already_paid,
    "party_fee_insufficient" to R.string.err_party_fee_insufficient,
    "custom_photos_invalid" to R.string.err_custom_photos_invalid,
    "live_request_stage" to R.string.err_live_request_stage,
    "too_many_attempts" to R.string.err_rate_limited,
    "validation" to R.string.err_validation,
    // ══════════════════════════════════════════════════════════════════
    // **وأسبابُ رفض العرض — كلٌّ باسمه** (`OFFER-EXP`، ٢٠٢٦-٠٩-٣٠)
    // ══════════════════════════════════════════════════════════════════
    //
    // **وكان `item_already_discounted` بلا خانةٍ ومفتاحُه بلا خانة**
    // فيقع على «تعذّر الاتصال» — **ورآه المالكُ على صنفٍ حجزه عرضٌ
    // منتهٍ**: **يظنّ الشبكةَ مقطوعةً والمنصّةُ تقول «مشغول».**
    // والأربعةُ الباقيةُ تقع على «تحقّق من البيانات» — **ولا تقول أيَّها.**
    "item_already_discounted" to R.string.err_item_already_discounted,
    "bad_offer_discount" to R.string.err_bad_offer_discount,
    "bad_offer_window" to R.string.err_bad_offer_window,
    "offer_needs_title" to R.string.err_offer_needs_title,
    "bad_offer_kind" to R.string.err_bad_offer_kind,
    "offer_amount_over_price" to R.string.err_offer_amount_over_price,
    "offer_item_unavailable" to R.string.err_offer_item_unavailable,
    // **وعرضُ رحّال غو يغلب عرضَ المتجر** (قرارُ المالك ٢٠٢٦-١٠-١٥) — يبلغ تطبيقَي المتجر والمندوب.
    "offer_platform_live" to R.string.err_offer_platform_live,
    "item_price_too_high" to R.string.err_item_price_too_high,
    // **رقمُ المادّة بالأمين** (٢٠٢٦-١١-٠٤) — `catalog/item_link.go`.
    "external_code_taken" to R.string.err_external_code_taken,
    "external_code_invalid" to R.string.err_external_code_invalid,
    "bulk_percent_invalid" to R.string.err_bulk_percent_invalid,
    "bulk_amount_invalid" to R.string.err_bulk_amount_invalid,
    "preset_invalid" to R.string.err_preset_invalid,
    // **مزامنةُ الأمين** (٢٠٢٦-١٠-١٩) — `catalog/pricesync*.go`.
    "price_sync_empty" to R.string.err_price_sync_empty,
    "ameen_off" to R.string.err_ameen_off,
    "price_sync_file_type" to R.string.err_price_sync_file_type,
    "price_sync_mapping" to R.string.err_price_sync_mapping,
    // **سعرُ الصرف** (٢٠٢٦-١٠-١٢) — `catalog/usd.go`.
    "exchange_rate_required" to R.string.err_exchange_rate_required,
    "exchange_rate_invalid" to R.string.err_exchange_rate_invalid,
    "exchange_rate_jump" to R.string.err_exchange_rate_jump,
    "item_text_too_long" to R.string.err_item_text_too_long,
    "item_name_too_long" to R.string.err_item_name_too_long,
    "text_too_long" to R.string.err_text_too_long,
    // **حارسُ النصوص** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — لفظٌ مسيءٌ أو رمزٌ في اسمٍ أو عنوان.
    "text_offensive" to R.string.err_text_offensive,
    "text_bad_chars" to R.string.err_text_bad_chars,
    "update_required" to R.string.err_update_required,
    // **طلبٌ من عدّة متاجر** (٢٠٢٦-١١-٠٦) — `transition` على محطّة.
    "stop_not_arrived" to R.string.err_stop_not_arrived,
    "stop_not_live" to R.string.err_stop_not_live,
    "stops_in_hand" to R.string.err_stops_in_hand,
    "compensation_store_required" to R.string.err_compensation_store_required,
    "merchant_dispute_open" to R.string.err_merchant_dispute_open,
    // **وكلُّ سببٍ باسمه** — انظر `orders/models.go`.
    "no_items" to R.string.err_no_items,
    "no_address" to R.string.err_no_address,
    "bad_merchant" to R.string.err_bad_merchant,
    "bad_payment" to R.string.err_bad_payment,
    "bad_qty" to R.string.err_bad_qty,
    "item_gone" to R.string.err_item_gone,
    // ── الدخول ────────────────────────────────────────────────────────
    "invalid_credentials" to R.string.err_unauthorized,
    "otp_send_failed" to R.string.err_otp_send_failed,
    // **ورقمٌ بلا واتساب لا يصله رمز** — وهو أوّلُ ما يلقاه من يُسجّل،
    // **فظهر رمزُه خاماً (`no_whatsapp`) في أوّل تجربة** (٢٠٢٦-٠٨-١٤).
    "no_whatsapp" to R.string.err_no_whatsapp,
    // ── الورديّة والطلبات ─────────────────────────────────────────────
    "whatsapp_required" to R.string.err_whatsapp_required,
    "has_active_orders" to R.string.err_has_active_orders,
    "store_commission_required" to R.string.err_store_commission_required,
    "store_commission_not_fixable" to R.string.err_store_commission_not_fixable,
    "store_commission_debt_paid" to R.string.err_store_commission_debt_paid,
    "store_commission_reason" to R.string.err_store_commission_reason,
    "store_commission_invalid" to R.string.err_store_commission_invalid,
    "shift_locked" to R.string.err_shift_locked,
    "shift_close_reason" to R.string.err_shift_close_reason,
    "shift_not_locked" to R.string.err_shift_not_locked,
    // **دورةُ قبض الكابتن** (٢٠٢٦-١٢-٠٧) — يومي/أسبوعي/شهري وبس.
    "payout_cycle_invalid" to R.string.err_payout_cycle_invalid,
    "order_taken" to R.string.err_order_taken,
    "offer_not_yours" to R.string.err_offer_not_yours,
    "not_on_shift" to R.string.err_not_on_shift,
    "cash_limit_reached" to R.string.err_cash_limit,
    // **والتأخّرُ بالتسليم سببُه سببُه** (قرارُ المالك ٢٠٢٦-١٠-١٥) — لا «بلغت السقف».
    "cash_overdue" to R.string.err_cash_overdue,
    "too_many_active_orders" to R.string.err_too_many_active,
    "not_your_order" to R.string.err_not_your_order,
    // **موقعُ الزبون المباشر لطلبٍ ليس في طريقه** (٢٠٢٦-١٠-١٦) — والخدمةُ تقف به.
    "live_location_inactive" to R.string.err_live_location_inactive,
    "live_location_not_yet" to R.string.err_live_location_not_yet,
    "live_location_elsewhere" to R.string.err_live_location_elsewhere,
    "prize_mixed" to R.string.err_prize_mixed,
    "prize_no_balance" to R.string.err_prize_no_balance,
    "prize_no_promo" to R.string.err_prize_no_promo,
    "prize_order_locked" to R.string.err_prize_order_locked,
    "prize_balance_insufficient" to R.string.err_prize_balance_insufficient,
    "prizes_not_started" to R.string.err_prizes_not_started,
    "delivery_proof_required" to R.string.err_proof_required,
    "proof_not_at_door" to R.string.err_proof_not_at_door,
    "bad_fail_reason" to R.string.err_bad_fail_reason,
    // **زرُّ «لدي مشكلة» لكلّ مرحلةٍ عملُها** (قرارُ المالك ٢٠٢٦-١٠-٠٢).
    "fail_reason_wrong_stage" to R.string.err_fail_reason_wrong_stage,
    "report_wrong_stage" to R.string.err_fail_reason_wrong_stage,
    "door_wait" to R.string.err_door_wait,
    // **والتركُ بسببٍ وقبل الاستلام وحدَه، ولا يعود الطلبُ لتاركه** (قرارُ المالك ٢٠٢٦-١٠-٠٢).
    "release_reason_required" to R.string.err_release_reason_required,
    "release_wrong_stage" to R.string.err_release_wrong_stage,
    "driver_excluded" to R.string.err_driver_excluded,
    // **وعند الباب الإدارةُ تُنهي** — السائقُ يبلّغ والطلبُ معه (٢٠٢٦-١٠-٠٢).
    "door_needs_ops" to R.string.err_door_needs_ops,
    "order_not_at_door" to R.string.err_order_not_at_door,
    "door_bad_action" to R.string.err_door_bad_action,
    "door_bad_fault" to R.string.err_door_bad_action,
    // **ومن يدفع لا يوافق الذنب** (٢٠٢٦-١٠-١٥) — بابُ الإدارة، والنصُّ نصُّ أخيه.
    "door_bad_choice" to R.string.err_door_bad_action,
    // ── الحساب ────────────────────────────────────────────────────────
    "wrong_password" to R.string.acc_wrong_password,
    // **وكلمةُ المرور الحاليّة بعينها** — كان المحرّكُ يردّ
    // `invalid_credentials` فتُقرأ «رقمُ الهاتف أو كلمةُ المرور غير
    // صحيحة»، **ولا رقمَ في نموذج التبديل أصلا.**
    "wrong_current_password" to R.string.acc_wrong_password,
    "weak_password" to R.string.acc_weak_password,
    // ── موانعُ حذف الحساب ─────────────────────────────────────────────
    //
    // **خمسةٌ كانت تُعرض خامّةً** — والزرُّ يبدو معطَّلاً لصاحبه.
    "wallet_not_empty" to R.string.err_wallet_not_empty,
    "cash_not_settled" to R.string.err_cash_not_settled,
    "owns_merchants" to R.string.err_owns_merchants,
    "open_orders" to R.string.err_open_orders,
    "admin_cannot_delete" to R.string.err_admin_cannot_delete,
    // **ورمزُ المحرّك `invalid_otp` لا `otp_invalid`** — كان الاسمُ
    // مقلوباً في الخريطة، **فيسقط إلى عرض الرمز الخام** ويقرأ صاحبُه
    // إنجليزيّةً لا تعني له شيئاً. (شكوى المالك ٢٠٢٦-٠٨-١٨.)
    "invalid_otp" to R.string.acc_bad_code,
    "otp_invalid" to R.string.acc_bad_code,
    "invalid_code" to R.string.acc_bad_code,
    "phone_taken" to R.string.acc_phone_taken,
    "phone_exists" to R.string.acc_phone_taken,
    "invalid_phone" to R.string.err_invalid_phone,
    "bad_phone" to R.string.err_invalid_phone,
    "invalid_image" to R.string.acc_photo_bad,
    "image_dimensions" to R.string.acc_photo_too_large,
    "image_too_large" to R.string.acc_photo_too_large,
    "upload_failed" to R.string.acc_photo_failed,
    // ── المال ─────────────────────────────────────────────────────────
    "insufficient_balance" to R.string.wal_not_enough,
    "payout_pending" to R.string.wal_pending_exists,
    "tip_invalid" to R.string.err_tip_invalid,
    "tip_not_allowed" to R.string.err_tip_not_allowed,
    // ── السجلّ والبلاغات ──────────────────────────────────────────────
    "complaint_already_open" to R.string.hist_already_open,
    "already_rated" to R.string.hist_already_rated,
    "ticket_resolved" to R.string.err_ticket_resolved,
    // **ولا متجرَ في الطلب الخاصّ** — ورمزٌ يصل بلا ترجمةٍ يُعرض
    // لاتينيّاً على شاشةٍ عربيّة.
    "no_merchant" to R.string.err_no_merchant,
    "complaint_window_passed" to R.string.err_complaint_window,
    "order_not_closed" to R.string.err_order_not_closed,
    "bad_complaint_reason" to R.string.err_bad_fail_reason,
    // ── الباقي: كلُّ رمزٍ يردّه المحرّكُ ويصل هاتفا ──────────────────
    //
    // **كشفها `check-app-error-codes`** — وكانت تُعرض خامّة.
    "invalid_role" to R.string.err_invalid_role,
    "self_action" to R.string.err_self_action,
    // **ورمزا حارسِ الدور المحميّ** (٢٠٢٦-٠٩-١٢) — **بابُهما إدارةٌ
    // لا هاتف**، **ونصٌّ هنا ثمنُه سطران** ويمنع لاتينيّةً خامّةً على
    // شاشةٍ عربيّةٍ إن بلغها يوماً.
    "owner_role_protected" to R.string.err_owner_role_protected,
    "last_owner" to R.string.err_last_owner,
    "role_not_creatable" to R.string.err_role_not_creatable,
    "role_grant_retired" to R.string.err_role_grant_retired,
    "pin_required" to R.string.err_pin_required,
    "pin_invalid" to R.string.err_pin_invalid,
    "pin_locked" to R.string.err_pin_locked,
    "pin_format" to R.string.err_pin_format,
    "pin_challenge" to R.string.err_pin_challenge,
    "pin_not_set" to R.string.err_pin_not_set,
    "whatsapp_unverified" to R.string.err_whatsapp_unverified,
    "role_conflict" to R.string.err_role_conflict,
    "role_driver_sales_conflict" to R.string.err_role_driver_sales_conflict,
    "merchant_needs_store" to R.string.err_merchant_needs_store,
    "name_too_short" to R.string.err_name_too_short,
    "invalid_invite_code" to R.string.err_invalid_invite_code,
    "not_custom_order" to R.string.err_not_custom_order,
    "custom_not_assigned" to R.string.err_custom_not_assigned,
    "custom_not_agreed" to R.string.err_custom_not_agreed,
    // ── عرضُ السعر المخصَّص وتأكيدُه (Batch 2a) ──
    "quote_changed" to R.string.err_quote_changed,
    "wallet_scope_locked" to R.string.err_wallet_scope_locked,
    "order_changed" to R.string.err_order_changed,
    "wallet_scope_not_allowed" to R.string.err_wallet_scope_not_allowed,
    // ── شام كاش: شحن المحفظة والدفع عند الباب ──
    "shamcash_topup_disabled" to R.string.err_shamcash_topup_disabled,
    "shamcash_topup_min" to R.string.err_shamcash_topup_min,
    "shamcash_txn_duplicate" to R.string.err_shamcash_txn_duplicate,
    "shamcash_txn_invalid" to R.string.err_shamcash_txn_invalid,
    "shamcash_topup_pending_limit" to R.string.err_shamcash_topup_pending_limit,
    "shamcash_customer_only" to R.string.err_shamcash_customer_only,
    "shamcash_disabled" to R.string.err_shamcash_disabled,
    "wallet_full_removed" to R.string.err_wallet_full_removed,
    "no_open_order_debts" to R.string.err_no_open_order_debts,
    "stuck_goods_none" to R.string.err_stuck_goods_none,
    "stuck_goods_decided" to R.string.err_stuck_goods_decided,
    "quote_not_confirmed" to R.string.err_quote_not_confirmed,
    "delivery_code_wrong" to R.string.err_delivery_code_wrong,
    "category_in_use" to R.string.err_category_in_use,
    "delivery_code_locked" to R.string.err_delivery_code_locked,
    "goods_not_documented" to R.string.err_goods_not_documented,
    "agree_wrong_step" to R.string.err_agree_wrong_step,
    "custom_locked" to R.string.err_custom_locked,
    // ── تعديلُ سعر الخاصّ بعد الاستلام وحذفُ الصنف غير المتوفّر (قرارا المالك ٢٠٢٦-١٠-١٥) ──
    "quote_reconfirm_pending" to R.string.err_quote_reconfirm_pending,
    "quote_nothing_pending" to R.string.err_quote_nothing_pending,
    // **الكابتن يطلب تعديل ثمن البضاعة بعد الاستلام** (قرارُ المالك ٢٠٢٦-١١-٠٦).
    "price_request_stage" to R.string.err_price_request_stage,
    "price_request_pending" to R.string.err_price_request_pending,
    "price_request_same" to R.string.err_price_request_same,
    "price_request_off" to R.string.err_price_request_off,
    "price_request_reason" to R.string.err_price_request_reason,
    "price_request_too_far" to R.string.err_price_request_too_far,
    // **«إحضار»: مبلغُ السائق وموافقةُ المتجر** (قرارُ المالك ٢٠٢٦-١٠-١٦).
    "fetch_amount_stage" to R.string.err_fetch_amount_stage,
    "fetch_amount_stale" to R.string.err_fetch_amount_stale,
    "fetch_amount_not_approved" to R.string.err_fetch_amount_not_approved,
    "item_unavailable_too_late" to R.string.err_item_unavailable_too_late,
    "item_unavailable_last_item" to R.string.err_item_unavailable_last_item,
    "item_unavailable_not_standard" to R.string.err_item_unavailable_not_standard,
    // **تعديلُ الطلب العاديّ** (قرارُ المالك ٢٠٢٦-١١-٠٣) — بابُ اللوحة، ويُترجم إن بلغ هاتفاً.
    "order_edit_not_standard" to R.string.err_order_edit_not_standard,
    "order_edit_closed" to R.string.err_order_edit_closed,
    "order_edit_after_pickup" to R.string.err_order_edit_after_pickup,
    "edit_request_stage" to R.string.err_edit_request_stage,
    "edit_request_pending_deliver" to R.string.err_edit_request_pending_deliver,
    "edit_request_empty" to R.string.err_edit_request_empty,
    "edit_request_stale" to R.string.err_edit_request_stale,
    "wa_goods_not_whatsapp" to R.string.err_wa_goods_not_whatsapp,
    "fee_request_stage" to R.string.err_fee_request_stage,
    "fee_request_same" to R.string.err_fee_request_same,
    "fee_request_not_pending" to R.string.err_fee_request_not_pending,
    "fee_request_stale" to R.string.err_fee_request_stale,
    "edit_request_not_pending" to R.string.err_edit_request_not_pending,
    "edit_request_reject_reason" to R.string.err_edit_request_reject_reason,
    "order_edit_last_item" to R.string.err_order_edit_last_item,
    "order_edit_store_not_in_order" to R.string.err_order_edit_store_not_in_order,
    "order_edit_no_change" to R.string.err_order_edit_no_change,
    "order_edit_reason_required" to R.string.err_order_edit_reason_required,
    "order_edit_settlement_state" to R.string.err_order_edit_settlement_state,
    "order_edit_needs_driver" to R.string.err_order_edit_needs_driver,
    // **«تعديل الأجرة»** (قرارُ المالك ٢٠٢٦-١١-١٨) — بابُ اللوحة، ويُترجم إن بلغ هاتفاً.
    // **«صاروا طلبين»** (قرارُ المالك ٢٠٢٦-١٢-٠٦) — زرّ الكابتن.
    "fee_manual_locked" to R.string.err_fee_manual_locked,
    "split_already" to R.string.err_split_already,
    "split_none" to R.string.err_split_none,
    "split_no_extra" to R.string.err_split_no_extra,
    "split_not_applicable" to R.string.err_split_not_applicable,
    "split_request_not_found" to R.string.err_split_request_not_found,
    "fee_edit_range" to R.string.err_fee_edit_range,
    "fee_edit_cash_collected" to R.string.err_fee_edit_cash_collected,
    "fee_edit_merchant_wallet" to R.string.err_fee_edit_merchant_wallet,
    "fee_edit_not_agreed" to R.string.err_fee_edit_not_agreed,
    // ── مشترياتٌ من متجرٍ تابع (قرارُ المالك ٢٠٢٦-١٠-١٥) ──
    "partner_not_purchase" to R.string.err_partner_not_purchase,
    "partner_goods_documented" to R.string.err_partner_goods_documented,
    "partner_merchant_inactive" to R.string.err_partner_merchant_inactive,
    // ── حدّا الأجرة وسقفُ الثمن ومنعُ احتيال التسليم (قرارُ المالك ٢٠٢٦-١٠-٠٣ مساءً) ──
    "custom_fee_out_of_range" to R.string.err_custom_fee_out_of_range,
    "custom_goods_too_high" to R.string.err_custom_goods_too_high,
    // ── ثمنُ البضاعة بالدولار (قرارُ المالك ٢٠٢٦-١١-٠٩) ──
    "custom_goods_usd_too_high" to R.string.err_custom_goods_usd_too_high,
    "goods_usd_not_purchase" to R.string.err_goods_usd_not_purchase,
    "price_request_currency" to R.string.err_price_request_currency,
    "proof_too_far" to R.string.err_proof_too_far,
    "proof_mocked" to R.string.err_proof_mocked,
    // ── عدّاد الدرّاجة عند فتح الدوام وسكّره (قرارُ المالك ٢٠٢٦-١١-٠٥) ──
    "odometer_required" to R.string.err_odometer_required,
    "odometer_bad_km" to R.string.err_odometer_bad_km,
    "odometer_photo_required" to R.string.err_odometer_photo_required,
    "odometer_wrong_phase" to R.string.err_odometer_wrong_phase,
    "odometer_lower" to R.string.err_odometer_lower,
    "odometer_check" to R.string.err_odometer_check,
    "proof_no_location" to R.string.err_proof_no_location,
    "merchant_closed" to R.string.err_merchant_closed,
    // **ومتجرٌ موقوفٌ يُقرأ ولا يُكتب فيه** (A4) — **حارسُ الخادم هو
    // الحُجّة**: لو أرسل التطبيقُ كتابةً رغم شاشة الإيقاف، يعود ٤٠٣
    // `store_suspended` فيُقرأ عربيّاً لا خامّاً. وهو غيرُ «موقوف الحساب»
    // (`user_suspended`): إيقافُ متجرٍ واحدٍ لا صاحبِه.
    "store_suspended" to R.string.err_store_suspended,
    // **«أضف فرع»** (٢٠٢٦-١١-١٠) — طلبٌ مفتوحٌ بالاسم نفسِه أو بلغنا الحدَّ، وطلبٌ قُرّر فيه.
    "branch_request_pending" to R.string.err_branch_request_pending,
    "branch_request_decided" to R.string.err_branch_request_decided,
    // **والدفعُ نقداً موقوفٌ مؤقّتاً** — (٢٠٢٦-٠٨-٢٣). **والرسالةُ
    // تقول البديل**: المحفظةُ مفتوحةٌ له.
    "cash_blocked" to R.string.err_cash_blocked,
    // **وسقفُ نقد الزبون غيرِ المسدَّد** — غيرُ سقف السائق (`cash_limit_exceeded`):
    // **قيمةُ الطلب تعبر ما يُسمح به نقداً عند الاستلام**، والمحفظةُ بديلٌ.
    "cod_limit_exceeded" to R.string.err_cod_limit_exceeded,
    "multi_source_order" to R.string.err_multi_source_order,
    "too_many_sources" to R.string.err_too_many_sources,
    "item_unavailable" to R.string.err_item_unavailable,
    // **المشروباتُ للمطاعم وحدَها** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
    "drinks_not_allowed" to R.string.err_drinks_not_allowed,
    "invalid_items" to R.string.err_invalid_items,
    "out_of_zone" to R.string.err_out_of_zone,
    // ── السلطةُ الإداريّةُ عند الإنشاء (Batch 3a) ──
    //
    // **محافظةٌ/مدينةٌ لم تُطلَق، أو موضعٌ لا مدينةَ تحويه** — صار الإنشاءُ
    // يردّها (كانت للقراءة وحدَها)، **وبنصوصِ الإتاحة نفسِها** (`ServiceReason`)
    // فلا يفترق رفضُ الإنشاء عن شرحِ الشاشة.
    "province_not_supported" to R.string.av_province_not_supported,
    "city_not_supported" to R.string.av_city_not_supported,
    "area_not_supported" to R.string.av_area_not_supported,
    "below_min_order" to R.string.err_below_min_order,
    "delivery_credit_exhausted" to R.string.err_delivery_credit_exhausted,
    "merchant_delivery_unpaid" to R.string.err_merchant_delivery_unpaid,
    "too_many_open_orders" to R.string.err_too_many_open_orders,
    "invalid_promo" to R.string.err_invalid_promo,
    // **ولكلّ سببِ رفضٍ للكود نصُّه** (قرارُ المالك ٢٠٢٦-١٠-١٥).
    "promo_min_order" to R.string.err_promo_min_order,
    "promo_already_used" to R.string.err_promo_already_used,
    "promo_first_order_only" to R.string.err_promo_first_order_only,
    "promo_exhausted" to R.string.err_promo_exhausted,
    // **كودٌ مربوطٌ بحسابٍ آخر** (قرارُ المالك ٢٠٢٦-١١-٠٦) — مكافأةُ البلاغ لصاحبها وحدَه.
    "promo_not_yours" to R.string.err_promo_not_yours,
    "promo_expired" to R.string.err_promo_expired,
    "invalid_transition" to R.string.err_invalid_transition,
    "driver_required" to R.string.err_driver_required,
    "cancel_window_passed" to R.string.err_cancel_window_passed,
    "not_delivered" to R.string.err_not_delivered,
    "invalid_stars" to R.string.err_invalid_stars,
    "rate_own_client" to R.string.err_rate_own_client,
    "invalid_amount" to R.string.err_invalid_amount,
    "invalid_category" to R.string.err_invalid_category,
    // **تسويةُ مستحقّات المتجر — أبوابُ الأدمن**: لا تبلغ هذه الرموزُ عميلَ
    // هاتفٍ عمليّاً (صلاحيّةٌ ماليّةٌ + خطوةُ تحقّق)، لكنّها في حزمتَي
    // orders/catalog فيُطلب لها نصٌّ عربيٌّ اتّساقاً مع الحارس.
    "settlement_method_invalid" to R.string.err_settlement_method_invalid,
    "settlement_wallet_removed" to R.string.err_settlement_wallet_removed,
    "settlement_not_found" to R.string.err_settlement_not_found,
    "settlement_not_cash" to R.string.err_settlement_not_cash,
    "settlement_not_payable" to R.string.err_settlement_not_payable,
    "order_not_finished" to R.string.err_order_not_finished,
    "merchant_location_required" to R.string.err_merchant_location_required,
    "owner_required" to R.string.err_owner_required,
    "invalid_hours" to R.string.err_invalid_hours,
    "code_taken" to R.string.err_code_taken,
    "section_not_empty" to R.string.err_section_not_empty,
    "section_required" to R.string.err_section_required,
    // **سببُ نقل المتجر بين المندوبَين إلزاميّ** — بابُ أدمن (لا يبلغ الهاتفَ
    // عمليّاً)، لكنّ حارسَ الرموز يفحص حزمةَ `catalog` فيلزمه تعيينٌ ونصّ.
    "transfer_reason_required" to R.string.err_transfer_reason_required,
    "invalid_zone" to R.string.err_invalid_zone,
    "zone_has_open_orders" to R.string.err_zone_has_open_orders,
    "over_settle" to R.string.err_over_settle,
    "cash_limit_exceeded" to R.string.err_cash_limit_exceeded,
    // ── رموزٌ تولد في `internal/server` وتبلغ الهاتف — `XG-45` ────────
    //
    // **وحارسُ الرموز كان يتخطّى `server` كلَّها** لأنّ فيها أبوابَ
    // الإدارة — **فسقط منها ما يمرّ به كلُّ نداءٍ من هاتف.**
    //
    // **وأوّلُها `auth_unavailable`**: يخرج من وسيط التوثيق نفسِه
    // (`R16`)، **فيبلغ التطبيقاتِ الأربعةَ جميعاً.**
    // **وبابُ الإطلاق** — **يبلغ الأربعةَ كلَّها**: الزبونُ عند الطلب،
    // والسائقُ عند بدء الدوام، والمندوبُ عند ضمّ متجر.
    //
    // **وهو ٥٠٣ لا ٤٠٣**: **«ليس الآن» لا «لستَ أهلاً»** — ومن خلطهما
    // أخبر الزبونَ أنّه ممنوعٌ وهو مسموحٌ غداً.
    "coverage_unavailable" to R.string.err_coverage_unavailable,
    "bad_point" to R.string.err_bad_point,
    "launch_closed" to R.string.err_launch_closed,
    "temporarily_unavailable" to R.string.err_temporarily_unavailable,
    // **والقاعدةُ متوقّفة** — يُقال فوراً (db_watch.go، ٢٠٢٦-١٠-٠٩).
    "service_busy" to R.string.err_service_busy,
    "platform_closed_now" to R.string.err_platform_closed_now,
    "zone_closed_now" to R.string.err_zone_closed_now,
    "no_drivers_on_shift" to R.string.err_no_drivers_on_shift,
    "service_now_available" to R.string.err_service_now_available,
    "reason_mismatch" to R.string.err_reason_mismatch,
    "password_change_required" to R.string.err_password_change_required,
    "auth_unavailable" to R.string.err_auth_unavailable,
    // **CUST-DEF-002: «قيد المعالجة» يُقال صريحاً لا «تعذّر الاتصال».**
    // **وكان `in_progress` بلا خانةٍ فيقع على `err_internal` («تعذّر
    // الاتصال — حاول بعد قليل») — فيُغري بإعادةٍ تُنشئ طلباً ثانياً**،
    // **ويُسجَّل حادثةً زائفةً** (`code !in CODES`). والرسالةُ الصحيحةُ
    // «العملية قيد التنفيذ — انتظر قليلا ولا تعدها».
    "in_progress" to R.string.err_in_progress,
    "idempotency_reclaimed" to R.string.err_in_progress,
    // **CAF-02: «مفتاحٌ لجسمين» يُقال صريحاً لا «تعذّر الاتصال».**
    // **عُدِّلت السلّةُ ومحاولةٌ سابقةٌ لم تُحسَم** — **لا يُنشأ طلبٌ
    // ثانٍ فوق سابقٍ قد نجح**؛ يُوجَّه إلى «طلباتي» قبل محاولةٍ جديدة.
    "idempotency_key_reused" to R.string.err_key_reused,
    "too_many_addresses" to R.string.err_too_many_addresses,
    "already_returned" to R.string.err_already_returned,
    // **مشوارُ إرجاع البضاعة** (قرارُ المالك ٢٠٢٦-١٠-٠٣).
    "return_bad_target" to R.string.err_return_bad_target,
    "return_store_refused" to R.string.err_return_store_refused,
    "no_return_trip" to R.string.err_no_return_trip,
    "goods_already_handed" to R.string.err_goods_already_handed,
    "merchant_no_returns" to R.string.err_merchant_no_returns,
    "order_not_returnable" to R.string.err_order_not_returnable,
    "not_readyable" to R.string.err_not_readyable,
    // ── طلبٌ واحدٌ بعدّة محطّات (قرارُ المالك ٢٠٢٦-١١-٠٥) ─────────────────
    "use_part" to R.string.err_use_part,
    "parts_pending" to R.string.err_parts_pending,
    "part_removal_pending" to R.string.err_part_removal_pending,
    "reason_required" to R.string.err_reason_required,
    // ── قسمُ الحسابات (قراراتُ المالك ٢٠٢٦-١٠-٠٤) ─────────────────────
    "temp_password_expired" to R.string.err_temp_password_expired,
    "rep_inactive" to R.string.err_rep_inactive,
    "merchant_ban_locked" to R.string.err_merchant_ban_locked,
    "rep_commission_out_of_range" to R.string.err_rep_commission_out_of_range,
    "accident_check_required" to R.string.err_accident_check_required,
    // **شروطُ العمل الجديدة** (قرارُ المالك ٢٠٢٦-١١-٠٥) — قبل فتح الدوام.
    "driver_terms_required" to R.string.err_driver_terms_required,
    "terms_version_changed" to R.string.err_terms_version_changed,
    "never_picked_up" to R.string.err_never_picked_up,
    "payout_below_min" to R.string.err_payout_below_min,
    "payout_closed" to R.string.err_payout_closed,
    "payout_not_allowed" to R.string.err_payout_not_allowed,
    "invite_required" to R.string.err_invite_required,
    "lead_already_converted" to R.string.err_lead_already_converted,
    "lead_not_needs_info" to R.string.err_lead_not_needs_info,
    "bad_bbox" to R.string.err_bad_request,
    // ── المحادثةُ والوجود ─ `CAF-18` (`CUST-20-019`) ───────────────────
    //
    // **ثلاثةُ رموزٍ كانت تسقط على `err_internal` («تعذّر الاتصال — حاول
    // بعد قليل»)** — **ورسالةٌ تقول «تعذّر الاتصال» لعطبٍ ليس اتصالاً
    // تُرسل صاحبَها يفحص شبكتَه بلا داعٍ.** **فلكلٍّ نصُّه**: القناةُ
    // مغلقةٌ لأنّ الطلبَ انتهى، أو لا سائقَ بعدُ، أو لم يُوجَد المطلوب.
    "not_found" to R.string.err_not_found,
    "comms_closed" to R.string.err_comms_closed,
    "comms_no_driver" to R.string.err_comms_no_driver,
    // **صورةٌ وصوتٌ في الحديث** (قرارُ المالك ٢٠٢٦-١١-١٢).
    "chat_attachments_limit" to R.string.err_chat_attachments_limit,
    "chat_photo_held" to R.string.err_chat_photo_held,
    "chat_message_not_held" to R.string.err_chat_message_not_held,
    "invalid_audio" to R.string.err_invalid_audio,
    "audio_too_large" to R.string.err_audio_too_large,
    // **«ما استلمت العمولة»** (٢٠٢٦-١٠-٢٦) — بابُ لوحةٍ، والحارسُ يطلب نصَّه لأنّه في `orders`.
    "commission_waiver_reason_required" to R.string.err_commission_waiver_reason_required,
    "commission_waiver_not_delivered" to R.string.err_commission_waiver_not_delivered,
    "commission_waiver_not_standard" to R.string.err_commission_waiver_not_standard,
    "commission_waiver_no_commission" to R.string.err_commission_waiver_no_commission,
    "commission_already_waived" to R.string.err_commission_already_waived,
    "commission_waiver_not_driver_cash" to R.string.err_commission_waiver_not_driver_cash,
    "commission_waiver_wallet_store" to R.string.err_commission_waiver_wallet_store,
    "commission_waiver_driver_cash_short" to R.string.err_commission_waiver_driver_cash_short,
    // **«تصحيح: الطلب انلغى»** (٢٠٢٦-١٠-٢٨) — بابُ لوحةٍ، والحارسُ يطلب نصَّه لأنّه في `orders`.
    "undeliver_reason_required" to R.string.err_undeliver_reason_required,
    "undeliver_admin_only" to R.string.err_undeliver_admin_only,
    "undeliver_not_standard" to R.string.err_undeliver_not_standard,
    "undeliver_not_delivered" to R.string.err_undeliver_not_delivered,
    "undeliver_commission_waived" to R.string.err_undeliver_commission_waived,
)

/**
 * ══════════════════════════════════════════════════════════════════════
 * **`err` — سببُ الخطأ بالعربيّة، من أيّ مكان**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (بلاغُ المالك ٢٠٢٦-٠٨-٢٦: «لا أريد نصوصاً أجنبيّةً غير مفهومة ولا
 *  مفاتيح… وتأكّد أنّ رسائل النجاح والفشل مبنيّةٌ بشكلٍ مركزيٍّ
 *  وصحيح».)
 *
 * # ولماذا وُجدت
 *
 * **و`apiError` تحتاج `Context`** — فمن كان في `ViewModel` بلا
 * `Application` كتب `it.message ?: "تعذّر…"` **وانتهى.**
 *
 * **وقِيس في تطبيق المتجر ٢٠٢٦-٠٨-٢٦**: عشرون موضعاً هكذا،
 * **و`it.message` في نداءٍ فاشلٍ هو رمزُ الخادم الخام** — فيقرأ صاحبُ
 * المتجر `merchant_closed` أو `validation` بدل جملةٍ يفهمها.
 *
 * **والنصُّ الاحتياطيُّ كان يُخفي ذلك عنّا**: يبدو عربيّاً في الشيفرة،
 * **ولا يُعرض إلّا حين تكون الرسالةُ فارغة** — وهي نادراً ما تكون.
 *
 * # ولا تحتاج سياقا
 *
 * **وتقرأ السياقَ من التطبيق نفسِه** (`AppCore`) — فتُنادى من أيّ
 * موضع، **ولا يبقى عذرٌ لكتابة رسالةٍ بيد.**
 */
fun err(e: Throwable): String = apiError(AppCore.get().app, e)

/**
 * backAtText **موعدُ العودة نصّاً قصيراً** — و`null` إن لم يُعرَف.
 *
 * **ولا يُخترَع موعد**: **خادمٌ لا يعرف متى يعود لا يُنطَق عنه.**
 *
 * **ويُنسَّق بمنطقة الجهاز** — **وهي منطقةُ من يقرأ**: **والحكمُ وقع
 * في الخادم قبل أن يصل هذا النصّ.**
 *
 * **وتاريخٌ لا يُحلَّل يُبتلَع** — **ورسالةُ «ليس الآن» أنفعُ من رسالةِ
 * عطبٍ لأنّ حقلاً جاء مشوَّهاً.**
 */
fun backAtText(raw: String?): String? {
    val v = raw?.trim().orEmpty()
    if (v.isEmpty()) return null
    return try {
        val at = java.time.OffsetDateTime.parse(v)
        java.time.format.DateTimeFormatter
            .ofPattern("h:mm a", java.util.Locale("ar"))
            .format(at.atZoneSameInstant(java.time.ZoneId.systemDefault()))
    } catch (_: java.time.format.DateTimeParseException) {
        null
    }
}
