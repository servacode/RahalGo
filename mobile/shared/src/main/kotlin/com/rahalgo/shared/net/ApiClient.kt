package com.rahalgo.shared.net

import com.rahalgo.shared.model.ApiErrorBody
import com.rahalgo.shared.model.Envelope
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.timeout
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.request.forms.submitFormWithBinaryData
import io.ktor.client.request.get
import io.ktor.client.request.header
import io.ktor.client.request.request
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.http.ContentType
import io.ktor.http.HttpMethod
import io.ktor.http.contentType
import io.ktor.serialization.kotlinx.json.json
import kotlinx.serialization.json.Json

/**
 * ══════════════════════════════════════════════════════════════════════
 * **عميل المحرّك — واحد لكل التطبيقات**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (`GROUND-RULES.md` §7.1: الشبكة في `shared` لا في التطبيق.)
 *
 * # ما يفعله في كل نداء
 *
 * **يضع ترويسة نوع العميل** (`X-RahalGo-Client`) — وهي التي تفصل جلسة
 * التطبيق عن جلسة المتصفّح في المحرّك (هجرة `0099`). **وبلاها يُقرأ
 * التطبيق متصفّحا فيُخرج صاحبه من الويب** كلما فتحه.
 *
 * **ويفكّ الغلاف**: المحرّك يلفّ كل رد في `{"data": …}` والخطأ في
 * `{"error": …}`. **فمن قرأ الجسم مباشرة قرأ الغلاف لا المحتوى.**
 *
 * **ويجدّد التوكن مرّة عند ٤٠١ ثمّ يعيد النداء** — كما يفعل عميل الويب
 * منذ زمن. **وبلاه يخرج السائق كل ساعة** حين تنتهي مهلة توكن الوصول.
 */
class ApiClient(
    // ══════════════════════════════════════════════════════════════════
    // **`@PublishedApi internal` لا `private`**
    // ══════════════════════════════════════════════════════════════════
    //
    // **الدالّة المضمَّنة تُنسخ في موضع ندائها** — أي في وحدة أخرى، فلا
    // تصل ما هو خاصّ. **والتضمين شرط هنا**: `reified` هي التي تجعل
    // `call<User>(…)` تعرف نوعها، **وبدونها يُمرَّر محوّل JSON يدويا في
    // كل نداء.**
    //
    // **و`internal` لا `public`**: تُرى داخل الوحدة وحدها، **فلا تصير
    // جزءا من واجهة يعتمد عليها غيرها.**
    @PublishedApi internal val baseUrl: String,
    @PublishedApi internal val client: String,
    @PublishedApi internal val session: SessionStore,
    /**
     * **رقمُ نسخة التطبيق** — يُرسل في كلّ نداء. انظر `VERSION_HEADER`.
     *
     * **وآخرُ المُعامِلات بافتراضٍ صفر** — **ومن أقحمه في الوسط كسر كلَّ
     * نداءٍ موضعيٍّ قائم.**
     */
    @PublishedApi internal val version: Int = 0,
) {
    @PublishedApi internal val json = Json {
        // **وحقل جديد في المحرّك لا يُسقط التطبيق القديم** — يُتجاهل.
        // **وبلا هذا ينكسر كل تطبيق منشور مع أول حقل يُضاف.**
        ignoreUnknownKeys = true
        // **وحقل ناقص يأخذ قيمة النموذج الافتراضية** لا يُسقط الفكّ.
        explicitNulls = false
        // ══════════════════════════════════════════════════════════════
        // **ولا تساهلَ عامٌّ في الفكّ** (`B9-SC`، ٢٠٢٦-٠٩-١٦)
        // ══════════════════════════════════════════════════════════════
        //
        // **وكان `coerceInputValues = true` هنا يوماً** — **أُضيف
        // ليُصلح `"logo": null`.** **وأصلحه، وأخفى ما هو أخطرُ منه.**
        //
        // # ما كان سيُخفى
        //
        // **وأكثرُ حقولنا لها قيمٌ افتراضيّة** — **فالتساهلُ يحوّل كلَّ
        // `null` واصلةٍ إلى قيمةٍ مقبولةٍ صامتة:**
        //
        //	`"available": null`   ⇒ **`true`** — **صنفٌ لا يُباع يُعرَض للطلب**
        //	`"total": null`       ⇒ **صفر**   — **مالٌ يُقرأ صفراً**
        //	`"cash_due": null`    ⇒ **صفر**   — **ذمّةٌ تختفي**
        //	`"otp_login": null`   ⇒ **`true`** — **بابٌ يُعرَض وقد أُغلق**
        //
        // **وعطبُ عقدٍ بين محرّكٍ وحزمةٍ يجب أن يُسمَع لا أن يُبتلع** —
        // **وردٌّ لا يُفهَم يُردّ، ولا يُخترَع له معنىً معقول.**
        //
        // **والحقلُ الذي يجوز أن يكون عدماً يُقال في نوعه** — **كما
        // صار `Platform.logo`.**
    }

    // ══════════════════════════════════════════════════════════════════
    // **واتّصالٌ ميّتٌ لا يُعاد إليه** — `NET-STUCK`، ٢٠٢٦-٠٩-٣٠
    // ══════════════════════════════════════════════════════════════════
    //
    // **رُئي على جهاز المالك**: انقطعت الشبكةُ عن التطبيق صامتةً ثمّ عادت،
    // **فبقي كلُّ نداءٍ يسقط بمهلة ٢٠ ثانية** — `me/summary` · `my/wallet` ·
    // `rep/merchants` — **حتّى أُغلق التطبيقُ وفُتح.** والمحرّكُ الافتراضيُّ
    // يُبقي اتّصالَه (`HTTP/2` واحدٌ تتقاسمه النداءاتُ كلُّها) **ولا يعلم أنّه
    // مات.** **والشبكةُ الجوّالةُ تفعل هذا كلَّ يوم** — تسقط وتعود بلا إعلان.
    //
    // **فشيئان**: نبضٌ على الاتّصال (`pingInterval`) يكشف موتَه بنفسه، **وكلُّ
    // مهلةٍ أو عطبِ شبكةٍ يطرح الاتّصالاتِ القائمة** — فالنداءُ التالي يفتح
    // جديداً بدل أن ينتظر على الميّت.
    @PublishedApi internal val okhttp: okhttp3.OkHttpClient = okhttp3.OkHttpClient.Builder()
        .pingInterval(15, java.util.concurrent.TimeUnit.SECONDS)
        // **والأسماءُ الصامتةُ لا تقطع عن الخادم** — انظر `RahalDns`.
        .dns(RahalDns.shared)
        .build()

    /** **يطرح الاتّصالاتِ القائمة** — بعد مهلةٍ أو عطبِ شبكة. */
    @PublishedApi internal fun dropDeadConnections() {
        runCatching { okhttp.connectionPool.evictAll() }
        runCatching { onReach?.invoke(false) }
    }

    /**
     * **أيصل الخادمُ؟** — يُبلَّغ بعد كلّ نداء: ردٌّ (أيّاً كان رمزُه) ⇒ نعم،
     * ومهلةٌ أو عطبُ شبكة ⇒ لا. (`NET-STUCK`، الخطوة ١٥.)
     *
     * **ومراقبُ الجهاز لا يكفي**: شبكةٌ جوّالةٌ ضعيفةٌ تبقى «متّصلة» عند
     * النظام والخادمُ لا يُجيب — **فتُعرض أرقامٌ قديمةٌ كأنّها الآن.**
     */
    var onReach: ((Boolean) -> Unit)? = null

    @PublishedApi internal fun reached() {
        runCatching { onReach?.invoke(true) }
    }

    @PublishedApi internal val http = HttpClient(io.ktor.client.engine.okhttp.OkHttp) {
        engine { preconfigured = okhttp }
        install(ContentNegotiation) { json(json) }
        // ══════════════════════════════════════════════════════════════
        // **مهلٌ من قياسٍ لا من ذكرى خادمٍ مضى** (`B9`، ٢٠٢٦-٠٩-١٦)
        // ══════════════════════════════════════════════════════════════
        //
        // # ما كان ولماذا تبدّل
        //
        // **كانت تسعين ثانيةً لأنّ الخطّة المجّانيّة في Render تُنيم
        // الخدمة** — **وأوّلُ نداءٍ بعدها يوقظها في ثلاثين إلى ستّين.**
        //
        // **والمحرّكُ اليومَ على خادمٍ مخصَّصٍ لا ينام** (`CX33`، منذ
        // ٢٠٢٦-٠٨-١٥) — **والذكرى بقيت في الشيفرة بعد أن ذهب سببُها.**
        //
        // # وما قِيس (٢٠٢٦-٠٩-١٦)
        //
        //	أبطأُ بابٍ على التجهيز        ٢٦ مل.ث (`my/orders`)
        //	وسيطُ الأبواب                 ٢–١٣ مل.ث
        //	زمنُ الوصول من جهازٍ حقيقيّ    ٢٦٥ مل.ث (وسيط)
        //	منها للاتّصال و`TLS`          ١٨٤ مل.ث
        //
        // **فتسعون ثانيةً ليست سعةً بل صمتاً**: **من انقطعت شبكتُه في
        // نفقٍ ينتظر دوّارةً دقيقةً ونصفاً قبل أن يُقال له شيء.**
        //
        // # والعشرون أضعافُ أضعافِ المقيس
        //
        // **ولا تقطع على شبكةٍ بطيئةٍ صادقة** — **وشبكةُ الرقّة تُبطئ
        // ولا تُوقف ثلاثين ضعفا.**
        //
        // **والاتّصالُ وحدَه خمسَ عشرةَ** — **وهو أبطأُ ما في الرحلة
        // على شبكةٍ محمولة.**
        //
        // **والرفعُ يأخذ مهلتَه بنفسه** — **صورةٌ على شبكةٍ بطيئةٍ
        // ليست نداءً يُقاس بالملّي** (انظر `upload`).
        install(HttpTimeout) {
            connectTimeoutMillis = 15_000
            socketTimeoutMillis = 20_000
            requestTimeoutMillis = 20_000
        }
    }

    /**
     * **أيردّ خادمُنا الآن؟** — وأيُّ ردٍّ منه جواب. يُسأل حين لا يُصدّق أندرويدُ الشبكة (`Net`).
     */
    suspend fun ping(): Boolean = try {
        http.get("$baseUrl/healthz") {
            timeout {
                connectTimeoutMillis = 6_000
                requestTimeoutMillis = 8_000
            }
        }
        reached()
        true
    } catch (e: java.io.IOException) {
        runCatching { okhttp.connectionPool.evictAll() }
        runCatching { onReach?.invoke(false) }
        false
    }

    /** خطأ من المحرّك — **يحمل رمزه ومفتاح رسالته كما قالهما.** */
    class ApiException(
        val status: Int,
        val body: ApiErrorBody,
    ) : Exception("api ${body.code} ($status)")

    /**
     * نداء مصادَق — **يجدّد ويعيد مرّة واحدة عند ٤٠١.**
     *
     * **ومرّة واحدة لا حلقة**: توكن تجديد ميّت يعيد ٤٠١ إلى الأبد،
     * **فيدور التطبيق في مكانه ويستنزف البطارية** بدل أن يطلب دخولا.
     */
    suspend inline fun <reified T> call(
        path: String,
        method: HttpMethod = HttpMethod.Get,
        body: Any? = null,
        idempotencyKey: String? = null,
        /** **ساعةُ الجهاز لحظةَ الإرسال** — انظر [DEVICE_TIME_HEADER]. */
        deviceTime: Boolean = false,
    ): T {
        // ══════════════════════════════════════════════════════════════
        // **ولا يُنادى بابٌ مصادَقٌ بلا جلسة**
        // ══════════════════════════════════════════════════════════════
        //
        // **قِيس على المحاكي (٢٠٢٦-٠٨-١٤)**: الزائرُ يفتح تطبيقَ الزبون
        // **فتنطلق نداءاتُ الحساب والطلبات فتردّ ٤٠١** — والسجلُّ
        // يمتلئ، **والشاشةُ تدور ثمّ تقول «الجلسة منتهية» لمن لم يدخل
        // قطّ.**
        //
        // **والحارسُ هنا لا في كلّ نموذج**: كلُّ نموذجٍ يجلب في `init`،
        // **وحارسٌ يُكتب في عشرة مواضعَ يُنسى في أحدها.**
        //
        // **ورحلةُ شبكةٍ تُرسَل لتُردّ ٤٠١ حزمةٌ تُهدر** على من يتصفّح.
        if (session.accessToken().isEmpty() && session.refreshToken().isEmpty()) {
            throw ApiException(401, ApiErrorBody(code = "not_signed_in"))
        }
        try {
            return raw(path, method, body, idempotencyKey, session.accessToken(), deviceTime)
        } catch (e: ApiException) {
            if (e.status != 401 || session.refreshToken().isEmpty()) {
                // ══════════════════════════════════════════════════════════
                // **وجلسةٌ ماتت بلا توكنِ تجديدٍ تُساق كأختها** (`GAP-DRV-SESSION-01`)
                // ══════════════════════════════════════════════════════════
                //
                // **كان يُرمى الخطأُ هنا صامتاً**، فيُعرَض نصّاً في موضعه
                // **وصاحبُه «داخلٌ» ظاهريّاً** — وهو عينُ ما تمنعه `Obs 3`
                // في الفرع الذي تحته.
                //
                // **والفرقُ بين الطريقين لا يُقرأ من الشاشة**: كلاهما ٤٠١
                // وكلاهما جلسةٌ ماتت، **ويَعلق المستخدمُ في أحدهما فقط.**
                //
                // **وشُهد على الجهاز ٢٠٢٦-٠٩-٢٩ والطلبُ في يد السائق عند باب
                // الزبون**: «انتهت جلستك — ادخل من جديد» مرّتين في الشاشة،
                // **ولا مسارَ دخولٍ ولا زرَّ خروج**، وإعادةُ التشغيل لا تُخرجه.
                //
                // **والشرطُ ٤٠١ وحدَها**: خروجٌ قسريٌّ على انقطاعٍ لحظيٍّ أسوأُ
                // من رسالة — **يجد نفسَه خارجاً والطلبُ في يده.**
                if (e.status == 401) {
                    reportSessionEnd(e.body.code, path, "no_refresh")
                    onSessionRejected?.invoke(e.body.code)
                }
                throw e
            }
            val firstCode = e.body.code
            try {
                refresh()
            } catch (re: ApiException) {
                // ══════════════════════════════════════════════════════════
                // **جلسةٌ رُفضت وسط العمل — تُساق عالميّاً** (`Obs 3`)
                // ══════════════════════════════════════════════════════════
                //
                // **التجديدُ فشل برفضٍ صريح ⇒ الجلسةُ ماتت**: لا تُترَك الشاشةُ
                // تعرض خطأً وصاحبُها «داخلٌ» ظاهريّاً — **يُساق إلى الخروج بحدٍّ
                // واحد** (كبوّابتَي التحديث والكلمة). **ويُفضَّل سببُ «جهازٌ آخر»**
                // من أيّ الإشارتين ظهر — انظر `SessionFailure.reason`.
                //
                // **ولا يُطرد على تعثّر** (٢٠٢٦-١٠-١٦): كان كلُّ فشلٍ للتجديد
                // يُخرج — ٥٠٣ و٥٠٠ و٤٢٩ معها. **وبابُ التجديد يتعثّر كما يتعثّر
                // غيرُه**، والجلسةُ سليمة. **فالمصنِّفُ واحدٌ** (`SessionFailure`).
                if (SessionFailure.endsSession(re.status, re.body.code)) {
                    reportSessionEnd(re.body.code, path, "refresh_failed:" + firstCode)
                    onSessionRejected?.invoke(SessionFailure.reason(firstCode, re.body.code))
                }
                throw re
            }
            try {
                return raw(path, method, body, idempotencyKey, session.accessToken(), deviceTime)
            } catch (again: ApiException) {
                // **وجلسةٌ جُدّدت ثمّ رُفضت في النداء نفسِه ماتت كذلك** — أُزيحت
                // بين التجديد والإعادة. **كانت تُرمى صامتةً** فتبقى الشاشةُ
                // «داخلةً» على بياناتٍ قديمة.
                if (again.status == 401 && SessionFailure.endsSession(again.status, again.body.code)) {
                    reportSessionEnd(again.body.code, path, "after_refresh")
                    onSessionRejected?.invoke(again.body.code)
                }
                throw again
            }
        }
    }

    /**
     * **التطبيقُ يُبلغ قبل أن يُخرج صاحبَه** (قرارُ المالك ٢٠٢٦-١٠-٢١) — الرمزُ والمسارُ
     * والحال، **ورمزُ التجديد ليُعرف صاحبُ الجلسة** (لا يُحفظ). **ولا ينتظره الخروج**:
     * مهلةُ ثلاث ثوانٍ وتعثّرُه صمت.
     */
    @PublishedApi
    internal suspend fun reportSessionEnd(code: String, path: String, detail: String) {
        runCatching {
            kotlinx.coroutines.withTimeout(3_000) {
                raw<Ack>(
                    "/api/v1/auth/client-report", HttpMethod.Post,
                    mapOf(
                        "code" to code, "path" to path, "detail" to detail,
                        "refresh_token" to session.refreshToken(),
                    ),
                    null, "",
                )
            }
        }
    }

    /** **الإرسالُ وحدَه** — بلا قراءةِ ردٍّ ولا إعادة. */
    @PublishedApi internal suspend fun send(
        path: String,
        method: HttpMethod,
        body: Any?,
        idempotencyKey: String?,
        token: String,
        deviceTime: Boolean = false,
    ): HttpResponse = http.request(baseUrl + path) {
        this.method = method
        header(CLIENT_HEADER, client)
        if (version > 0) header(VERSION_HEADER, version.toString())
        if (token.isNotEmpty()) header("Authorization", "Bearer $token")
        // **ومفتاح منع التكرار حيث يُطلب** — النقاط التي تكتب مالا
        // (انظر `server/idempotency.go` و`api/contract.json`).
        if (idempotencyKey != null) header("Idempotency-Key", idempotencyKey)
        // **وساعةُ الجهاز تُختَم هنا لا عند بناء الجسم** — لحظةَ خروج النداء نفسِه، فلا يدخل
        // في الفرق وقتُ تجديد التوكن ولا انتظارُ الطابور.
        if (deviceTime) header(DEVICE_TIME_HEADER, deviceTimeNow())
        if (body != null) {
            contentType(ContentType.Application.Json)
            setBody(body)
        }
    }

    /** نداء بلا تجديد — للدخول وما لا توكن له. */
    suspend inline fun <reified T> raw(
        path: String,
        method: HttpMethod = HttpMethod.Get,
        body: Any? = null,
        idempotencyKey: String? = null,
        token: String = "",
        deviceTime: Boolean = false,
    ): T {
        if (passwordChangePending && !allowedWhilePasswordPending(path)) {
            throw ApiException(403, ApiErrorBody(code = "password_change_required"))
        }
        val res: HttpResponse = try {
            send(path, method, body, idempotencyKey, token, deviceTime)
        } catch (e: io.ktor.client.plugins.HttpRequestTimeoutException) {
            dropDeadConnections()
            throw e
        } catch (e: java.io.IOException) {
            // ══════════════════════════════════════════════════════════
            // **والقراءةُ تُعاد مرّةً بصمت** — فحصُ المندوب ٢٠٢٦-١٠-٠١
            // ══════════════════════════════════════════════════════════
            //
            // **رُئي على الجهاز**: عاد النتُّ فضغط «أعد المحاولة» فسقطت
            // **مرّةً** ثمّ نجحت — **فالنداءُ الأوّلُ يقع على اتّصالٍ ميّتٍ في
            // المَسبَح**، وطرحُه يقع بعد سقوطه. **فيُطرح ويُعاد فوراً.**
            //
            // **والقراءةُ وحدَها** — **والكتابةُ لا تُعاد هنا ولو حملت مفتاحاً**:
            // يقرّرها صاحبُها، ومن أعادها هنا ضاعف ما لا يُرى.
            runCatching { okhttp.connectionPool.evictAll() }
            if (method != HttpMethod.Get) {
                dropDeadConnections()
                throw e
            }
            try {
                send(path, method, body, idempotencyKey, token, deviceTime)
            } catch (e2: java.io.IOException) {
                dropDeadConnections()
                throw e2
            }
        }
        reached()
        // **وبوّابةُ التحديث تُقرأ قبل أيّ شيء** — انظر `outdated`.
        if (res.status.value == 426) {
            // **ويُنادى مرّةً واحدةً** — عند أوّل ٤٢٦ لا في كلّ نداءٍ بعده.
            if (!outdated) {
                outdated = true
                onOutdated?.invoke()
            }
            throw ApiException(426, ApiErrorBody(code = "update_required"))
        }
        val env: Envelope<T> = res.body()
        val err = env.error
        if (err != null || env.data == null) {
            // **تبديلُ كلمةٍ مطلوبٌ يُساق عالميّاً** (`CUST-DEF-010`) — من أيّ
            // بابٍ مُقيَّدٍ، **كبوّابة التحديث** — والاستثناءُ يمرّ أيضاً.
            if (res.status.value == 403 && err?.code == "password_change_required") {
                passwordChangePending = true
                onPasswordChangeRequired?.invoke()
            }
            throw ApiException(res.status.value, err ?: ApiErrorBody(code = "internal"))
        }
        return env.data
    }

    /**
     * ══════════════════════════════════════════════════════════════════
     * **رفع ملفّ — نموذج متعدّد الأجزاء**
     * ══════════════════════════════════════════════════════════════════
     *
     * **والمحرّك يقرأ الصورة من `file` والحقول من جانبها** — لا JSON:
     * صورة في JSON تُرسَل مرمَّزةً بستّة وستّين، **فتكبر الثلث** وتُقرأ
     * كلُّها في الذاكرة مرّتين.
     *
     * **ولا يُجدَّد التوكن هنا**: الرفع يقع في لحظة التسليم، **وإعادة
     * إرسال صورة بعد تجديد** تكلّف السائق حزمته مرّتين. **ويكفي أنّ
     * الشاشة تنادي `me` قبله بثوانٍ.**
     *
     * # ويردّ جسمَه نصّا
     *
     * **كان يردّ لا شيء** — يرفع ويرمي ما ردّه المحرّك. **وأكثرُ الرفع
     * لا يحتاجه**: صورةُ الحساب تُعرض بإعادة قراءة `me`، وصورةُ التسليم
     * تُرفَع وتُنسى.
     *
     * **وصورةُ الصنف تحتاجه**: تُرفع أوّلاً فيردّ المحرّكُ معرّفَها،
     * **ثمّ يُرسَل المعرّفُ مع الصنف** — ومن رمى الردَّ رفع صورةً لا
     * يعرف اسمَها فلا يستطيع ربطَها بشيء.
     *
     * **ونصّاً لا نوعاً مفكوكا**: `reified` تُلزم التضمين، **والتضمينُ
     * هنا ينسخ جسمَ الرفع كلَّه في كلّ موضع ندائه.** ومن ناداه ولا
     * يريد الردَّ يتجاهله كما كان.
     */
    suspend fun upload(
        path: String,
        fileName: String,
        bytes: ByteArray,
        fields: Map<String, String> = emptyMap(),
        /** **نوعُ الملف** — صورةٌ افتراضاً، وصوتُ الحديث `audio/mp4`. */
        contentType: String = "image/jpeg",
    ): String {
        val res: HttpResponse = http.submitFormWithBinaryData(
            url = baseUrl + path,
            formData = io.ktor.client.request.forms.formData {
                for ((k, v) in fields) append(k, v)
                append(
                    "file",
                    bytes,
                    io.ktor.http.Headers.build {
                        append(io.ktor.http.HttpHeaders.ContentType, contentType)
                        append(
                            io.ktor.http.HttpHeaders.ContentDisposition,
                            "filename=\"" + fileName + "\"",
                        )
                    },
                )
            },
        ) {
            header(CLIENT_HEADER, client)
            if (version > 0) header(VERSION_HEADER, version.toString())
            header("Authorization", "Bearer " + session.accessToken())
            // **ومهلةُ الرفع ليست مهلةَ القراءة** — **صورةُ تسليمٍ على
            // شبكةٍ بطيئةٍ تحتاج دقيقتين، وقطعُها يعني إعادةَ رفعها
            // كلِّها وحزمةَ السائق مرّتين.**
            timeout {
                connectTimeoutMillis = 15_000
                socketTimeoutMillis = 120_000
                requestTimeoutMillis = 120_000
            }
        }
        if (res.status.value >= 400) {
            // ══════════════════════════════════════════════════════════
            // **والسببُ يُقرأ من الردّ لا يُخترع**
            // ══════════════════════════════════════════════════════════
            //
            // (شكوى المالك ٢٠٢٦-٠٨-١٣: «حاولتُ رفع صورةٍ ورفض، يقول خطأٌ
            //  بالرفع».)
            //
            // **كان يردّ `upload_failed` لكلّ شيء** — فيقرأ صاحبُه
            // كلمةً واحدةً سواءٌ كانت الصورةُ أكبرَ من الحدّ، أو جلستُه
            // انتهت، أو الملفُّ ليس صورة. **وثلاثةُ أسبابٍ باسمٍ واحدٍ
            // لا يُصلَح أحدُها**: لا يعرف أيَّها وقع.
            //
            // **والمحرّكُ يقولها في جسم الردّ** (`errors.too_large`
            // و`errors.bad_image`) — **وكان يُرمى.**
            val body = runCatching { res.body<Envelope<Unit>>().error }.getOrNull()
            throw ApiException(
                res.status.value,
                body ?: ApiErrorBody(code = "upload_failed"),
            )
        }
        return res.body<String>()
    }

    /**
     * **يجلب ملفّاً خاماً** — شعارَ المنصّة للورقة المطبوعة.
     *
     * (شكوى المالك ٢٠٢٦-٠٨-١٣: «بس كأنّه ما جاب لوغو المنصّة، جاب لوغو
     *  فيه حرف ر؟».)
     *
     * **ولا يُترك للعارض أن يُنزّله**: `WebView` يبدأ الطباعةَ حين تنتهي
     * الصفحة، **والصورةُ قد تصل بعدها** — فتُطبع ورقةٌ بلا علامة.
     * **فتُجلَب بايتاتُها وتُدسّ في الصفحة** فتكون حاضرةً قبل أن تُرسم.
     *
     * **وفارغٌ عند أيّ تعثّر** — ورقةٌ بلا شعارٍ خيرٌ من ورقةٍ لا تُطبع.
     */
    suspend fun bytes(url: String): ByteArray = runCatching {
        http.get(url).body<ByteArray>()
    }.getOrDefault(ByteArray(0))

    /** يدوّر التوكن ويحفظ الجديد. */
    /**
     * ══════════════════════════════════════════════════════════════════
     * **تجديدُ الجلسة — واحدٌ في المرّة، ومن انتظر يأخذ ما جُدِّد**
     * ══════════════════════════════════════════════════════════════════
     *
     * # العطبُ الذي قِيس على المحاكي (٢٠٢٦-٠٨-١٣)
     *
     * **توكنُ التجديد يُستعمل مرّةً واحدة**: المحرّك يُبطله ويصدر غيرَه
     * (`identity.Refresh`) — **وهي قاعدةٌ صحيحة**، بها لا يُعاد استعمالُ
     * توكنٍ مسروق.
     *
     * **وكان التطبيقُ ينادي التجديدَ من كلّ نداءٍ يُردّ بـ٤٠١** — بلا
     * قفل. **وثلاثةُ نداءاتٍ تنطلق معاً عند الإقلاع** (الجلسةُ ·
     * الطلباتُ · تسجيلُ الجهاز): كلُّها تُردّ، **وكلُّها تجدّد بالتوكن
     * نفسِه.**
     *
     * **فيفوز الأوّل، ويحمل الثاني توكناً أُبطل قبل جزءٍ من الثانية** —
     * فيردّ المحرّكُ `invalid_refresh`، **والشاشةُ تقرؤها «جلسةٌ
     * مرفوضة» فتمحو الحساب.**
     *
     * **وسائقٌ يُطرد وهو على الدرّاجة لا يعرف لماذا** — ولا أحدَ يعرف:
     * **الطردُ صحيحُ المنطق، والسببُ سباقٌ في الجهاز لا في الخادم.**
     *
     * # والقفلُ لا يكفي وحدَه
     *
     * **من انتظر عند الباب يجد الرايةَ قد رُفعت** — فلا ينادي بتوكنٍ
     * أُبطل: **يقرأ ما جُدِّد ويمضي.** ولولا هذا لَتحوّل السباقُ إلى
     * طابورٍ ينتهي بالخطأ نفسِه.
     */
    suspend fun refresh() {
        val had = session.refreshToken()
        refreshGate.lock()
        try {
            // **وقد جدّده غيري وأنا أنتظر** — فالتوكنُ الذي حملتُه لم
            // يعد هو المحفوظ، **ونداءٌ به يُبطل جلسةً سليمة.**
            val now = session.refreshToken()
            // **ومُسحت الجلسةُ وأنا أنتظر** (خروجٌ قسريٌّ من نداءٍ آخر) — فلا
            // يُقرأ المسحُ «تجديداً نجح» فيُعاد النداءُ بلا توكنٍ ويُطرق المحرّكُ
            // بلا داعٍ. **يُردّ في الجهاز** كما يُردّ الضيف.
            if (now.isEmpty()) throw ApiException(401, ApiErrorBody(code = SessionFailure.NOT_SIGNED_IN))
            if (now != had) return
            val result: com.rahalgo.shared.model.AuthResult = raw(
                "/api/v1/auth/refresh",
                HttpMethod.Post,
                mapOf("refresh_token" to had),
            )
            session.save(
                result.tokens.accessToken,
                result.tokens.refreshToken,
                result.tokens.accessExpiresAtMs(),
            )
        } finally {
            refreshGate.unlock()
        }
    }

    /** **بابُ التجديد** — لا يدخله اثنان معا. */
    @PublishedApi
    internal val refreshGate = kotlinx.coroutines.sync.Mutex()

    companion object {
        /**
         * ══════════════════════════════════════════════════════════════
         * **ونسخةٌ متخلّفةٌ تُعلَن مرّةً للتطبيق كلِّه**
         * ══════════════════════════════════════════════════════════════
         *
         * (طلبُ المالك ٢٠٢٦-٠٨-٢٥.)
         *
         * **والمحرّكُ يردّ ٤٢٦ على أيّ نداء** — **ومن عالجها في كلّ
         * شاشةٍ نسي شاشةً**، فتبقى تعمل وهي مكسورة.
         *
         * **فتُرفع رايةٌ واحدةٌ يقرؤها الغلاف** — فتُغلق الأبوابُ معاً.
         */
        @Volatile
        var outdated: Boolean = false

        /**
         * ══════════════════════════════════════════════════════════════
         * **ورايةٌ لا تُوقظ رسماً لا تُغلق باباً**
         * ══════════════════════════════════════════════════════════════
         *
         * **`outdated` متغيّرٌ عاديّ** — و`AppFrame` يقرؤه في سطرٍ قبل
         * كلّ شيء، **وكان التعليقُ يقول «تُقرأ مع كلّ إعادة رسمٍ فلا
         * تحتاج مراقباً».**
         *
         * **وهو افتراضٌ خاطئٌ عن Compose**: النطاقُ يُعاد بناؤه حين
         * تتبدّل **حالةٌ مُراقَبةٌ قرأها هو** — **ومتغيّرٌ عاديٌّ ليس
         * منها.** فتُرفع الرايةُ ولا يُعاد تقييمُ السطر أبداً.
         *
         * # وأثرُه مقيسٌ على جهازٍ حقيقيّ
         *
         * **المحرّكُ يردّ ٤٢٦ صحيحاً والتطبيقُ يعرض «لا يوجد اتصال
         * بالإنترنت»** — فيفحص المندوبُ الواي فاي والبيانات ويعيد
         * المحاولة، **ولا يعرف أنّ عليه تحديثَ تطبيقه.**
         *
         * **وشاشةٌ تكذب في سببِ التعطّل توجّه صاحبَها إلى إصلاح ما ليس
         * معطوباً.**
         *
         * # ولماذا نداءٌ لا حالةٌ في `:shared`
         *
         * **هذه الوحدةُ لا تعرف Compose ولا يجوز أن تعرفه** — تخدم
         * التطبيقاتِ الأربعةَ ولا تفترض إطارَ واجهة. **فتُخبر من يهمّه
         * الأمرُ ولا تحمل حالتَه.**
         *
         * **ويُنادى مرّةً واحدةً** — عند أوّل ٤٢٦، فلا يُغرق الغلافُ
         * بنداءاتٍ متكرّرة.
         *
         * (كشفه اختبارُ الميدان ٢٠٢٦-٠٨-٣١.)
         */
        @Volatile
        var onOutdated: (() -> Unit)? = null

        /**
         * **تبديلُ كلمةٍ مطلوبٌ — يُساق عالميّاً** (`CUST-DEF-010`).
         *
         * **المحرّكُ يسمح بـ`/auth/me` لمن يبدّل** ويُخفي العلَمَ فيه حين
         * `security.force_password_change` مُطفأ، **لكنّ أيَّ بابٍ مُقيَّدٍ
         * يردّ `403 password_change_required`.** فيُلتقَط من أيّ نداءٍ —
         * كبوّابة التحديث — فيُساق صاحبُه إلى شاشة التبديل مهما دخل.
         */
        @Volatile
        var onPasswordChangeRequired: (() -> Unit)? = null

        /**
         * **الكلمةُ يجب أن تُبدَّل — فلا يُنادى غيرُ بابها** (تقريرُ فحص المتجر،
         * ٢٠٢٦-١٠-٠١).
         *
         * **رُئي على الجهاز**: ستّةَ عشرَ ردّاً `403 password_change_required`
         * متتالياً — تسعُ شاشاتٍ تنادي عند الإقلاع وحلقةُ الطلبات كلَّ عشر ثوانٍ
         * خلف شاشة التبديل. **وأوّلُ رفضٍ يكفي**: بعده لا يخرج نداءٌ إلّا إلى
         * التبديل والخروج والهويّة، **والباقي يُردّ في الجهاز بلا شبكة.**
         * **ويُرفع حين تُبدَّل الكلمةُ أو يُخرَج.**
         */
        @Volatile
        var passwordChangePending: Boolean = false

        /** **ما يُنادى والكلمةُ معلّقة** — التبديلُ والخروجُ والهويّةُ والتجديد. */
        fun allowedWhilePasswordPending(path: String): Boolean =
            path.startsWith("/api/v1/auth/")

        /**
         * **جلسةٌ رُفضت وسط العمل — تُساق عالميّاً** (`Obs 3`).
         *
         * **يُنادى حين يفشل التجديدُ بعد ٤٠١** (الجلسةُ ماتت): دخولٌ جديدٌ من
         * جهازٍ آخر، أو إبطالٌ عامّ، أو توكنُ تجديدٍ منتهٍ. **والوسمُ يُمرَّر**
         * (`session_superseded` أو غيرُه) فيُعرَض السببُ الصحيح — «تم تسجيل خروجك…
         * من جهازٍ آخر» أو «انتهت جلستك». **ويُنادى من `:shared` بلا معرفةِ إطارِ
         * واجهة** — الغلافُ يُترجمه إلى خروجٍ ورسالة.
         *
         * **ويوصله `AppCore.install` مرّةً للعمليّة كلِّها** (`SessionEnd`) — لا
         * نموذجُ شاشة: **نموذجٌ أُتلف نطاقُه يبتلع الإشارةَ صامتاً**، وخدمةُ
         * السائق في الخلفيّة لا نموذجَ لها أصلاً.
         */
        @Volatile
        var onSessionRejected: ((String) -> Unit)? = null

        const val CLIENT_HEADER = "X-RahalGo-Client"

        /**
         * ══════════════════════════════════════════════════════════════
         * **ورقمُ النسخة يُرسل في كلّ نداء**
         * ══════════════════════════════════════════════════════════════
         *
         * (طلبُ المالك ٢٠٢٦-٠٨-٢٥: «مو معقول التطبيق يتحدّث والمستخدم
         *  ما عنده خبر».)
         *
         * **وبه يعرف المحرّكُ أنّ هذا الجهازَ على نسخةٍ عفا عليها
         * الزمن** — فيردّ `426` بدل أن ينكسر عنده شيءٌ بصمت.
         *
         * **ورأسٌ منفصلٌ لا ملحقٌ بالأوّل** — **ومن ألحقه به كسر
         * تحليلَ نوع العميل** في المحرّك (`client_kind`).
         */
        const val VERSION_HEADER = "X-RahalGo-Version"

        /**
         * ══════════════════════════════════════════════════════════════
         * **ساعةُ الجهاز لحظةَ الإرسال** (نسخة السائق 0.9.0، ٢٠٢٦-١١-٠٥)
         * ══════════════════════════════════════════════════════════════
         *
         * **وقتُ نقطة الموقع من ساعة الهاتف** — وهاتفٌ ساعتُه متأخّرةٌ ساعةً يُكتب موضعُه
         * قديماً فلا يُعرض عليه طلب. **فيُرسَل مع ندائَي الموقع وحدَهما** ما تقوله ساعتُه الآن،
         * **والمحرّكُ يصحّح الفرق** (`server/driver_clock.go`). والنسخُ القديمة لا ترسله فلا يتغيّر
         * لها شيء.
         */
        const val DEVICE_TIME_HEADER = "X-Device-Time"

        /** **ساعةُ الجهاز الآن** بصيغة `ISO-8601` — كما يُكتب وقتُ النقطة نفسُها. */
        @PublishedApi
        internal fun deviceTimeNow(): String =
            java.time.Instant.ofEpochMilli(System.currentTimeMillis()).toString()
    }
}

/**
 * **مخزن الجلسة — واجهة هنا وتنفيذ عند المنصة.**
 *
 * **و`shared` لا تعرف أندرويد** (القاعدة ٧.٢): حفظ التوكن يحتاج
 * `Context` و`EncryptedSharedPreferences` — **وكلاهما أندرويد خالص.**
 * فتُعرَّف الحاجة هنا ويُنفَّذ التخزين هناك.
 */
interface SessionStore {
    fun accessToken(): String
    fun refreshToken(): String

    /**
     * **متى ينتهي رمزُ الوصول** — **وصفرٌ يعني «لا يُعرف»** (`D19`).
     *
     * **ولا تُقرأ من داخل الرمز**: **المحرّكُ يقولها صراحةً**
     * (`access_expires_at`) — **وتفكيكُ `JWT` في الجهاز معجمٌ ثانٍ
     * يشيخ.**
     */
    fun accessExpiresAt(): Long

    /**
     * **ويُحفظ المنتهى مع الرمز** — **ولا يُترك اختياريّاً.**
     *
     * **ومن جعله وسيطاً بقيمةٍ افتراضيّةٍ صفراً** نسي موضعاً فحُفظ
     * رمزٌ بلا منتهى، **فلا يعرف الجهازُ أنّه انتهى ويبقى العطبُ
     * حيّاً في بابٍ واحد.**
     */
    fun save(access: String, refresh: String, accessExpiresAt: Long)
    fun clear()
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **ردّ لا يُقرأ محتواه — ويقبل أيّ شكل**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **وقع ٢٠٢٦-٠٨-١٢**: كُتب نوع ردّ إرسال الموقع `Map<String, String>`
 * من الذاكرة، **والمحرّك يردّ `{"saved": true}`** — قيمة منطقيّة لا نصّ.
 * **فسقط كلّ إرسال موقع** برسالة فكّ JSON، والخدمة تعمل ولا شيء يصل.
 *
 * **وأسوأ منه**: `accept` و`transition` **يردّان الطلب كاملا** لا
 * إقرارا — وكانا مكتوبين `Map<String, String>` كذلك.
 *
 * **فما لا يُقرأ محتواه يُفكّ إلى `JsonObject`** — يقبل النصّ والرقم
 * والمنطقيّ والكائن، **ولا يكسره حقل يُضاف في المحرّك.**
 */
typealias Ack = kotlinx.serialization.json.JsonObject
