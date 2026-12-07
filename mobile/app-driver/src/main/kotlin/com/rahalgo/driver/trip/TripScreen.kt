package com.rahalgo.driver.trip

import com.rahalgo.ui.RahalDivider
import com.rahalgo.navigation.TripMap
import com.rahalgo.navigation.MarkerIcons
import androidx.compose.animation.AnimatedVisibility
import com.rahalgo.ui.Countdown
import androidx.compose.foundation.layout.IntrinsicSize
import com.rahalgo.design.Rahal
import com.rahalgo.ui.etaText
import com.rahalgo.ui.minutesShort
import com.rahalgo.ui.dist
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import com.rahalgo.ui.Locating
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.compose.material3.Surface
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.ui.graphics.luminance
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.layout.width
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import com.rahalgo.driver.BuildConfig
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.rahalgo.driver.R
import com.rahalgo.ui.money
import com.rahalgo.ui.amountText
import com.rahalgo.ui.isUsd
import com.rahalgo.shared.model.DriverOrder
import com.rahalgo.shared.model.FailReasonItem
import com.rahalgo.ui.RahalButton
import com.rahalgo.ui.Tone
import com.rahalgo.ui.RahalTextButton
import org.maplibre.android.geometry.LatLng

/**
 * ══════════════════════════════════════════════════════════════════════
 * **الرحلة — خريطة وشريط وبطاقة**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (مواصفة المالك ٢٠٢٦-٠٨-١٢، `docs/DRIVER-APP-PLAN.md` §٣ب.)
 *
 * **ثلاث طبقات**: شريط خطّة السير فوق كلّ شيء · الخريطة · بطاقة سفليّة
 * فيها التفاصيل والأزرار.
 *
 * # ولماذا الشريط فوق
 *
 * **السائق ينظر إلى الشاشة ثانيةً واحدةً وهو واقف** — والشريط يقول أين
 * هو من الرحلة بلا قراءة: **قبلت ← إلى المتجر ← وصلت ← استلمت ← إلى
 * الزبون ← وصلت ← سلّمت.**
 *
 * # والوجهة تتبدّل بنفسها
 *
 * **عند «استلمت الطلب» تصير الوجهة الزبون** — لا يضغط شيئا. (مواصفة
 * المالك: «هون بشكل تلقائي الرحلة تتحوّل إلى الزبون».)
 */
@Composable
fun TripScreen(
    state: TripState,
    actions: TripActions,
    /** **الحديث المفتوح** — وفارغٌ يعني لوحا مطويّا. */
    chat: ChatState? = null,
    chatActions: ChatActions = ChatActions(send = {}, close = {}),
    /** **كم رسالةً تنتظره** — وصفرٌ يعني لا شارة. */
    chatUnread: Int = 0,
    /**
     * **بابُ إعادة الحساب** — وفارغٌ يعني «لا إعادة».
     *
     * **ويُبنى في الـViewModel** حيث يُعرف الطلبُ والخادم.
     */
    routeSource: com.rahalgo.navigation.RouteSource? = null,
    /**
     * **منسّقُ الكلام** — وفارغٌ يعني «لا إرشادَ صوتيّ».
     *
     * **ويُبنى في الـViewModel** فيعيش عبرَ إعادةِ إنشاء الشاشة.
     */
    voice: VoiceOrchestrator? = null,
    /**
     * **جلسةُ الملاحة** — **تُمرَّر ولا تُبنى هنا.**
     *
     * (بلاغُ المالك ٢٠٢٦-٠٨-٢٤: «المفروض الرحلة تبقى مستمرّة مهما
     *  حصل وأينما ذهب».)
     *
     * **وكانت تُبنى في التركيب فتموت بمغادرة الشاشة** — وقِيس أنّ
     * فتحَ تبويب «الطلبات» يُغلقها، **وأنّها لا تعود عند الرجوع.**
     * **وهي الآن في `OrdersViewModel`** فتنجو من التبويب ومن دورانِ
     * الجهاز ومن إعادةِ بناء الشاشة.
     */
    navSession: com.rahalgo.navigation.NavigationSession,
    /** **أالملاحقةُ تعمل؟** — من نموذج العرض، فتنجو من إعادة البناء. */
    following: Boolean = false,
    /** **ويُقلبها فعلُ إنسان** — لا أثرُ تركيب. */
    onFollow: (Boolean) -> Unit = {},
    /** **الرحلةُ التجريبيّة** — وقائمةٌ فارغةٌ تعني «أوقفها». */
    onReplay: (List<com.rahalgo.navigation.NavFix>) -> Unit = {},
    onReplayRetarget: (List<com.rahalgo.navigation.NavFix>) -> Unit = {},
    /** **الرحلةُ التجريبيّةُ مشغولةٌ لهذا الطلب** — فتبدأ الساقَ التالية وحدَها. */
    demoTrip: Boolean = false,
    demoLegEnd: com.rahalgo.navigation.GeoPoint? = null,
    /** **تشغيلُ التجربة قبل أن يوجد طريق** — الخاصُّ قبل الشراء. */
    onArmDemo: () -> Unit = {},
    /**
     * **أالصوتُ مكتوم؟** — (طلبُ المالك ٢٠٢٦-٠٨-٢٤: «تأكّد من زرّ
     * الصوت بحيث يستجيب بشكلٍ فوريّ».)
     *
     * **ويُمرَّر ولا يُقرأ من `VoiceOrchestrator.muted`** — **ذاك حقلٌ
     * عاديٌّ لا تراقبه الواجهة**، فيُكتم الصوتُ فوراً **وتبقى الأيقونةُ
     * على حالها** حتّى يُعيد شيءٌ آخرُ رسمَ الشاشة. **فيُضغط الزرُّ
     * فيُظنّ أنّه لم يعمل.**
     *
     * **وهذا حالٌ في نموذج العرض** — تراقبه الواجهةُ فيتبدّل في الإطار
     * التالي.
     */
    voiceMuted: Boolean = false,
) {
    val order = state.order
    if (order == null) {
        NoTrip(onOrders = actions.toOrders, delivered = state.justDelivered)
        return
    }

    // **ورحلةٌ فاعلةٌ تقفل الدرجَ الجانبيّ من لحظتها** (قرارُ المالك ٢٠٢٦-٠٩-٢٨):
    // لا يُفتَح بالسحب من الحافّة ولا ينازع الخريطةَ، **ولو قبل أن تُركَّب
    // الخريطة.** يُفتَح القفلُ حتماً عند نهاية الرحلة أو الخروج منها.
    com.rahalgo.ui.TripGestureLock()

    // ══════════════════════════════════════════════════════════════════
    // **ثلاثة أزرارٍ على الخريطة**
    // ══════════════════════════════════════════════════════════════════
    //
    // (مواصفة المالك ٢٠٢٦-٠٨-١٢ بصورة.)
    //
    //	ردَّني    ←  الكاميرا تعود إلى موضعي بعد أن قلّبتُ الخريطة بيدي
    //	اتبعني   ←  تلاحقني وأنا أسير، فلا أمسّها كلَّ دقيقة
    //	الملاحة  ←  أخرج إلى تطبيق الملاحة — الطريق والصوت ليسا عندنا
    //
    // **والملاحقة مُطفأةٌ حتّى تُطلب**: الفتحةُ الأولى تُظهر النقاط
    // كلَّها — **من رأى نفسَه ولم ير وجهتَه** لا يعرف أيّ جهةٍ يمضي.
    // **و«اتبعني» يُقرأ من نموذج العرض** — انظر `OrdersViewModel.following`:
    // **حالٌ تحكم شيئاً باقياً لا تعيش في شاشةٍ تُبنى وتُهدم.**
    val follow = following
    var recenter by rememberSaveable { mutableIntStateOf(0) }

    // ══════════════════════════════════════════════════════════════════
    // **و«موقعي» عند السائق توسيطٌ لا نداءُ موضع** (`MLW-14`، ٢٠٢٦-٠٩-١٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **وموضعُه يصل بتيّارٍ متّصلٍ من خدمة الورديّة** — **فلا يُفتح له
    // نداءٌ ثانٍ**: **ونداءُ موضعٍ ثالثٌ فوق تيّارٍ يعمل استنزافُ
    // بطّاريّةٍ بلا فائدة.**
    //
    // **والعطبُ الذي كان**: **`recenter` تُوسّط إن عُرف موضعُه، وإلّا
    // اتّسعت الكاميرا لتضمّ النقاطَ صامتة** — **فيضغط «موقعي» فتقفز
    // الخريطةُ إلى مكانٍ ليس هو**، **ولا سطرَ يقول لماذا.**
    //
    // **وأكثرُ ما يقع هذا حين تُطفأ خدمةُ الموقع** — **وهي التي لا
    // تُرى.**
    val locating = remember { Locating() }
    val hereContext = LocalContext.current

    // ══════════════════════════════════════════════════════════════════
    // **و«اتبعني» هو بوّابةُ الملاحة — لا زرَّ ثانٍ**
    // ══════════════════════════════════════════════════════════════════
    //
    // (المرحلة ١، بأمر المالك ٢٠٢٦-٠٨-٢٠: «عندما يكون السائق داخل
    //  جلسة رحلة نشطة».)
    //
    // **وزرّان لفعلٍ واحدٍ يسألان صاحبَهما أيَّهما يضغط** — والزرُّ
    // قائمٌ منذ ٢٠٢٦-٠٨-١٢ ومعناه «لاحقني وأنا أسير». **وهذا هو
    // معنى الملاحة بعينه.**
    //
    // **والجلسةُ تُفتح وتُغلق معه** — فمن أطفأه عاد الجهازُ إلى
    // ورديّته العاديّة في اللحظة: **بطّاريّةٌ لا تُستنزف في جيبٍ
    // واقف.**
    val navContext = LocalContext.current
    // ══════════════════════════════════════════════════════════════════
    // **ومسجّلُ الرحلة في بناء التطوير وحدَه**
    // ══════════════════════════════════════════════════════════════════
    //
    // (أمرُ المالك ٢٠٢٦-٠٨-٢٠: «اجعله خاصّاً ببناء Debug/QA قدر
    //  الإمكان، وليس تسجيلَ GPS دائماً في نسخة الإنتاج».)
    //
    // **وتسجيلُ مسارِ كلّ سائقٍ في كلّ رحلةٍ ليس فحصاً بل تتبّعا** —
    // **وملفٌّ يمتلئ في جيب من لا يعلم به لا يُبرَّر بأنّه محلّيّ.**
    //
    // **والقرارُ هنا لا في الوحدة**: الوحدةُ تقبل مسجّلاً أو لا تقبل،
    // **والتطبيقُ وحدَه يعرف أيَّ بناءٍ هو.**
    // **ولا `LaunchedEffect` تُشغّل وتُطفئ** — **إعادةُ بناء الشاشة
    // تُعيد تنفيذَها بقيمةٍ مُصفَّرةٍ فتُطفئ ملاحةً تعمل.** والقرارُ
    // في `onFollow` وحدَه: **فعلُ إنسانٍ لا أثرُ تركيب.**
    // ══════════════════════════════════════════════════════════════════
    // **والمسارُ يُسلَّم للجلسة — لا تحسبه الشاشة**
    // ══════════════════════════════════════════════════════════════════
    //
    // (المرحلة ٣أ، أمرُ المالك: «ولا تجعل UI نفسَها تحسب
    //  `RouteProgress` أو `OffRoute`».)
    //
    // **ويُنادى حين يتبدّل المسارُ وحدَه** — لا في كلّ رسم: **مسارٌ
    // يُسلَّم مرّتين يمحو تقدّمَ السائق مرّتين.**
    // **وعند تبدّل الطور أيضاً** (البند ١٩): من استلم البضاعةَ
    // **تتبدّل وجهتُه، فيزيد الجيلُ ويُطرح جوابٌ قديمٌ في الطريق.**
    /**
     * **سياقُ اللحظة** — يُحسب من الجلسة الحيّة لا يُخزَّن.
     *
     * **والحالُ الباقي في نموذج العرض** (البند ١٢)، **وهذا مشتقٌّ منه
     * ومن الملاحة** — فلا يضيع بالتدوير ولا يُكرَّر تخزينُه.
     */
    val routeTarget = if (state.step >= TripStep.PICKED_UP) {
        com.rahalgo.navigation.RouteTarget.DROPOFF
    } else {
        com.rahalgo.navigation.RouteTarget.PICKUP
    }

    /**
     * **تركيبُ المسار الموصى به** — كما كان.
     *
     * **وسببُه يُعلَن** (البند ٧): **تبدّلُ الطور وجهةٌ جديدة، وما
     * عداه أوّلُ مسارٍ للساق.** **واختيارُ السائق لا يمرّ من هنا** —
     * يمرّ من `state.committedRoute` ويُعلن سببَه بنفسه.
     */
    /**
     * ══════════════════════════════════════════════════════════════
     * **والهدفُ التجاريّ يُسلّم مع المسار**
     * ══════════════════════════════════════════════════════════════
     *
     * (إغلاقُ نقطة الالتقاط، ٢٠٢٦-٠٨-٢١.)
     *
     * **وهو من القاعدة لا من المحرّك**: `navLat/navLng` للمتجر،
     * و`lat/lng` للزبون — **وهي نفسُ ما تقيس عليه `near()`**،
     * فلا رقمان لحقيقةٍ واحدة.
     */
    LaunchedEffect(state.order?.id, state.step, state.order?.lat, state.order?.lng, state.order?.dropoffKnown, state.door) {
        val o = state.order
        navSession.setArrivalTarget(
            when {
                o == null -> null
                // **ولا وصولَ إلى بابٍ لا يُعرف** — «لدي توصيلة» بلا نقطةٍ يُكتب
                // مكانَها موقعُ المتجر، **فتُعلن الملاحةُ وصولَه وهو عند المتجر.**
                // **والبابُ هو الزبونُ الآن إن تحوّل الطريقُ إليه** (٢٠٢٦-١٠-١٦) — فيُعلَن الوصولُ
                // عنده لا عند دبّوسٍ خطأ (`state.door`)، **وإلّا فالدبّوسُ كما كان.**
                state.step >= TripStep.PICKED_UP && dropoffPoint(o) != null ->
                    state.door?.let { com.rahalgo.navigation.GeoPoint(it.latitude, it.longitude) }
                        ?: dropoffPoint(o)?.let { (la, ln) -> com.rahalgo.navigation.GeoPoint(la, ln) }
                state.step >= TripStep.PICKED_UP -> null
                o.navLat != null && o.navLng != null ->
                    com.rahalgo.navigation.GeoPoint(o.navLat!!, o.navLng!!)
                else -> null
            },
        )
    }

    /**
     * ══════════════════════════════════════════════════════════════
     * **وطلبُ الارتباط يُرسَل من هنا — المرحلة ٨ب**
     * ══════════════════════════════════════════════════════════════
     *
     * **و`driver-navigation` لا تعرف شبكة**: المُحلِّلُ يُخرج طلباً،
     * **والشاشةُ ترسله وتُعيد الحكم.**
     *
     * **ولا إعادةَ حسابٍ من هذا الردّ** (البند ٢١): الحكمُ يدخل
     * المُحلِّلَ، **وحالُه وحدَها تُنتج سبباً.**
     */
    val correlationAsk = navSession.correlationRequest
    LaunchedEffect(correlationAsk) {
        val ask = correlationAsk ?: return@LaunchedEffect
        actions.askCorrelation(
            ask.routeId,
            ask.fixes.map {
                com.rahalgo.shared.model.CorrelationFix(
                    lat = it.lat, lng = it.lng,
                    accuracyM = it.accuracyM.toDouble(), atMs = it.atMs,
                )
            },
        ) { navSession.onCorrelation(it) }
    }

    LaunchedEffect(state.navRoute, state.step) {
        navSession.setRoute(state.navRoute)
        // **والهويّةُ تُسلَّم مع المسار** — المرحلة ٨ب.
        navSession.routeId = state.navRouteId
        if (state.navRoute != null) {
            android.util.Log.i("RahalGo/perf", "route installed on TripScreen")
            actions.onRouteInstalled(
                navSession.generation,
                routeTarget,
                com.rahalgo.navigation.RouteInstallReason.INITIAL,
            )
        }
    }
    // ══════════════════════════════════════════════════════════════════
    // **وطرفُ الرحلة يُحقَن — ولا تعرف الملاحةُ طلبا**
    // ══════════════════════════════════════════════════════════════════
    //
    // (المرحلة ٤، البند ٢٥.)
    LaunchedEffect(state.step) {
        navSession.voicePlanner?.target = if (state.step >= TripStep.PICKED_UP) {
            com.rahalgo.navigation.TripTarget.DROPOFF
        } else {
            com.rahalgo.navigation.TripTarget.PICKUP
        }
    }
    // **وما قرّره المخطِّطُ يُسلَّم للمنسّق** — والشاشةُ ناقلٌ لا حاكم.
    LaunchedEffect(navSession.nav?.let { it to navSession.route }) {
        val nav = navSession.nav ?: return@LaunchedEffect
        // **ولا تنقل الشاشةُ التعليمات** — تنتقل من الجلسة إلى
        // المنسّق مباشرةً (`OrdersViewModel`): **وناقلٌ في شاشةٍ
        // ينقطع بفتح تبويب.**
    }
    // **ونهايةُ الملاحة تُنهي الصوت** — لا نهايةُ ظهورِ الشاشة.
    //
    // (أمرُ المالك، البند ١٩: «الصوتُ مرتبطٌ بـNavigation lifecycle
    //  وليس Activity visibility».)
    DisposableEffect(Unit) { onDispose { voice?.stop() } }
    // **ومغادرةُ الشاشة تُغلقها** — ومن خرج ونسي زرَّه ترك محرّكَ
    // موقعٍ يعمل بلا شاشةٍ تقرؤه.
    // **ولا تُغلق الملاحةُ بمغادرة الشاشة** — بلاغُ المالك
    // ٢٠٢٦-٠٨-٢٤. **وتُغلق بانتهاء الطلب** (`OrdersViewModel.closeNav`)
    // **أو بموت نموذج العرض** — وذاك مغادرةٌ حقّاً.

    // ══════════════════════════════════════════════════════════════════
    // **والنافذةُ الطافيةُ تُفتح للملاحة وحدَها**
    // ══════════════════════════════════════════════════════════════════
    //
    // (طلبُ المالك ٢٠٢٦-٠٨-٢٤: «ما لازم تتوقّف الخريطة».)
    //
    // **ومغادرةُ الشاشة تُطفئ العلم** — **ومن تركه مرفوعاً فتح نافذةً
    // طافيةً بعد أن أغلق السائقُ رحلتَه**، وهي تبقى على شاشته حتّى
    // يطردها بيده.
    // **والنشاطُ يُطلب من السياق ولو لُفّ** — `ContextWrapper` طبقاتٌ
    // في بعض السمات، **ومن قارن مرّةً واحدةً ردّ فارغاً بلا سبب.**
    val host = remember(navContext) {
        var c: android.content.Context? = navContext
        while (c is android.content.ContextWrapper && c !is com.rahalgo.driver.MainActivity) {
            c = c.baseContext
        }
        c as? com.rahalgo.driver.MainActivity
    }
    val floating = host?.floating
    // **وحضورُ شاشة الرحلة يُعلَن ويُسحب** — فاعتراضُ الرجوع لها
    // وحدَها، **ومن اعترضه في كلّ شاشةٍ حبس صاحبَه في «حسابي».**
    DisposableEffect(Unit) {
        host?.onTripScreen = true
        onDispose { host?.onTripScreen = false }
    }
    DisposableEffect(navSession.running) {
        host?.onNavigatingChanged(navSession.running)
        // **ولا يُطفأ عند مغادرة الشاشة** — الملاحةُ تعمل والتبويبُ
        // نظرة. **ويُطفأ بانتهاء الطلب** (`OrdersViewModel.closeNav`).
        onDispose { }
    }
    val inPip = floating?.inPip == true


    // ══════════════════════════════════════════════════════════════════
    // **اختيارُ المسار — إغلاقُ واجهة ٧، ٢٠٢٦-٠٨-٢١**
    // ══════════════════════════════════════════════════════════════════

    /**
     * ══════════════════════════════════════════════════════════════
     * **وحالُ الملاحة صحيح؟** — إغلاقُ صحّة الواجهة، البند ١٠
     * ══════════════════════════════════════════════════════════════
     *
     * **كان يُبنى على `offRoute` وحدَها وهو ناقص**: كاشفُ الاتّجاه
     * المعاكس **يقيس نسبةً إلى المسار**، **فقد يكون السائقُ داخلَ
     * الممرّ تماماً وهو يسير عكسَه** — `offRoute` تقول `ON_ROUTE`
     * والحالُ `WRONG_WAY`.
     *
     * **فصار من `NavSituation`** — الحالُ المحسومةُ من المرحلة ٥،
     * **وفيها الشكوكُ أيضاً تمنع.**
     */
    val navHealthy = com.rahalgo.navigation.RouteChoiceHealth.of(navSession.nav)

    val progressM = navSession.nav?.progress?.progressM ?: -1.0

    val choiceCtx = com.rahalgo.navigation.RouteChoiceMachine.Context(
        generation = navSession.generation,
        target = routeTarget,
        originLat = state.driver?.latitude ?: 0.0,
        originLng = state.driver?.longitude ?: 0.0,
        progressM = progressM,
        ageMs = 0L,
        healthy = navHealthy,
        showable = com.rahalgo.navigation.RouteChoiceHealth.showable(navSession.nav),
    )

    /**
     * **وما يُعرض** — يُحسب من الخيارات والسياق.
     *
     * **والبدائلُ الميّتةُ تختفي فرديّاً** (البند ٢٠).
     */
    val choiceUi = com.rahalgo.navigation.RouteChoiceMachine.present(
        state.routeChoices, choiceCtx,
    ).let { base ->
        when {
            base !is com.rahalgo.navigation.RouteChoiceUi.Available -> base
            state.choiceStale -> com.rahalgo.navigation.RouteChoiceUi.Stale(base.choices)
            state.choicePreview != null &&
                base.choices.alternatives.any { it.routeId == state.choicePreview } ->
                com.rahalgo.navigation.RouteChoiceUi.Previewing(
                    base.choices, state.choicePreview,
                )
            else -> base
        }
    }

    /**
     * **طلبُ البدائل بأحداثٍ لا في حلقة** — البندان ٢ و٤.
     *
     * **والملاحةُ لا تنتظرها**: `state.navRoute` تُسلَّم أعلاه،
     * **وهذه بعدها.**
     *
     * **والمفتاحُ الطورُ والجيل** — فتُطلب عند بدء ساقٍ نحو المتجر
     * وبعد الاستلام، **ولا تُطلب مع كلّ نبضةِ موقع.**
     */
    LaunchedEffect(state.order?.id, state.step, navSession.generation, navHealthy) {
        val current = navSession.route
        val driver = state.driver
        val reason = state.installReason

        /**
         * **والقرارُ من موضعٍ واحد** — البندان ٦ و٨.
         *
         * **وفيه أربعةُ شروط**: مسارٌ مركّب، وحالٌ صحيح،
         * وموضعٌ معلوم، **وسببٌ ليس اختيارَ السائق.**
         *
         * **فجيلٌ سبّبه اختيارُه لا يُطلق جلباً** — ولا تعود
         * اللوحةُ فورَ ما اختار.
         */
        val fetch = com.rahalgo.navigation.RouteChoiceGate.shouldFetch(
            hasRoute = current != null,
            healthy = navHealthy,
            hasOrigin = driver != null,
            reason = reason,
        )
        if (!fetch || current == null || driver == null) return@LaunchedEffect

        actions.loadAlternatives(
            navSession.generation,
            routeTarget,
            driver.latitude,
            driver.longitude,
            reason,
            com.rahalgo.navigation.RouteFingerprint.of(current),
            current.geometry,
        )
    }

    /**
     * **وتبدّلُ الوجهة يمسح فوراً** — البند ٢٢.
     *
     * **بدائلُ إلى المتجر لا تصلح بعد الاستلام** — ولا يبقى خطُّها
     * على الخريطة.
     */
    LaunchedEffect(routeTarget) { actions.clearChoices() }

    // ══════════════════════════════════════════════════════════════════
    // **وكلَّ دقيقتين وهو يسير: هل من طريقٍ أفضل؟** (طلبُ المالك ٢٠٢٦-١٠-٠٢)
    // ══════════════════════════════════════════════════════════════════
    //
    // **لا يُسأل** واقفاً، ولا قربَ الوجهة (٣٠٠م)، ولا والحالُ غيرُ سليمة أو يُعاد الحساب،
    // **ولا والبدائلُ معروضةٌ الآن لهذا الجيل** — فلا يُبدَّل ما ينظر إليه.
    LaunchedEffect(state.order?.id, routeTarget) {
        while (true) {
            kotlinx.coroutines.delay(BETTER_ROUTE_EVERY_MS)
            val nav = navSession.nav ?: continue
            val lat = nav.lat ?: continue
            val lng = nav.lng ?: continue
            if (nav.speedMps < 3.0 || nav.remainingM in 0.0..300.0) continue
            if (!com.rahalgo.navigation.RouteChoiceHealth.of(nav)) continue
            val shown = state.routeChoices
            if (shown != null && shown.generation == navSession.generation &&
                shown.alternatives.isNotEmpty() &&
                choiceUi !is com.rahalgo.navigation.RouteChoiceUi.Hidden
            ) {
                continue
            }
            actions.checkBetterRoute(navSession.generation, routeTarget, lat, lng)
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **الوصولُ يُسجَّل وحدَه — ولا زرَّ يُضغط**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-٢٣: «المقصودُ تقليلُ الأزرار والضغطِ
    //  عليها» — عند المتجر وعند الزبون كليهما.)
    //
    // # وكان الحارسُ مبنيّاً ولا أحدَ يسمعه
    //
    // **`ArrivalGuard` كاملٌ ومختبَرٌ منذ ٢٠٢٦-٠٨-٢١** بثلاث حالاتٍ
    // وحدودٍ ضبطها المالك (١٥ متراً). **وصفرُ استعمالٍ في هذا
    // التطبيق**: يقول «وصل» ولا شيء يقرؤه إلّا الصوتُ وكاشفُ
    // الشوارع المتوازية.
    //
    // # ولا «تراجع» — لأنّ الطريقَ في اتّجاهٍ واحد
    //
    // **جدولُ المحرّك** (`orders/statuses.go`) لا يعرف
    // `at_pickup → assigned` ولا `at_dropoff → on_the_way`.
    // **فشريطُ تراجعٍ يَعِد بما لا يستطيع.**
    //
    // **فالحمايةُ في شرط الإطلاق لا في زرٍّ بعده** — ثلاثةٌ معاً:
    //
    //   ١ · دقّةٌ ≤ ٣٠ م ونصفُ قطرٍ ١٥ م   ← داخلَ `ArrivalGuard`
    //   ٢ · **مكثٌ لا لحظة**              ← هنا
    //   ٣ · حالٌ مطابقٌ تماماً             ← هنا
    //
    // **والمكثُ هو الحارسُ الذي لا يملكه `ArrivalGuard`**: من مرّ
    // بالمتجر عابراً في طريقه إلى غيره يلمس الخمسةَ عشرَ متراً
    // ثانيةً واحدة، **فيُسجَّل وصولٌ لم يقع ولا سبيلَ لردّه.**
    //
    // # ولا يُسجَّل وصولٌ للمتجر في الطلب الخاصّ
    //
    // (تصحيحُ المالك ٢٠٢٦-٠٨-٠٩: «ما في شيء اسمه وصلتُ للمتجر».)
    // **والمحرّكُ يرفضه أصلاً** — فالحارسُ هنا يمنع نداءً يُردّ.
    val arrived = navSession.nav?.arrivedAtTarget == true
    val autoStatus = autoArrivalTarget(
        status = state.order?.status.orEmpty(),
        custom = state.order?.kind == "custom",
        dropoffKnown = state.order?.dropoffKnown != false,
        // **طلبُ المحطّات: وصولٌ لكلّ محطّة** — والمفتاحُ أدناه يحمل معرّفَها فلا يمنع الثانيةَ.
        stopPending = state.order?.takeIf { isMultiStop(it) }?.let { o ->
            currentStop(o)?.let { it.arrivedAt == null } ?: false
        },
    )
    // **ومرّةً واحدةً لكلّ طور** — والمفتاحُ الحالُ نفسُه:
    // **فمن سُجّل وصولُه إلى المتجر لا يُعاد تسجيلُه**، ووصولُ
    // الزبون طورٌ آخرُ بمفتاحٍ آخر.
    val autoFired = rememberSaveable { mutableStateOf("") }
    val autoStopId = state.order?.takeIf { isMultiStop(it) }?.let { currentStop(it)?.merchantId }.orEmpty()
    LaunchedEffect(arrived, autoStatus, state.busy, autoStopId) {
        val to = autoStatus ?: return@LaunchedEffect
        if (!arrived || state.busy || autoFired.value == to + autoStopId) return@LaunchedEffect
        // **والمكثُ ستُّ ثوانٍ** — **ودونها يكفي أن يقف عند إشارةٍ
        // أمام المتجر ليُحسب واصلا.**
        //
        // **ويُعاد الفحصُ بعدها**: `arrived` يتبدّل مع كلّ قراءة،
        // **فمن ابتعد أثناء المكث أُلغيت الدورةُ** — لأنّ
        // `LaunchedEffect` يُقتل عند تبدّل مفتاحه.
        // **وصارت ثلاثين** — طلبُ المالك ٢٠٢٦-١٠-٠٢: «بعد ٣٠ ثانيةً يتحوّل كأنّه
        // ضُغط»، **وهي مدّةُ `OrdersViewModel.ARRIVAL_HOLD_MS` نفسُها** فلا مدّتان.
        kotlinx.coroutines.delay(30_000L)
        if (navSession.nav?.arrivedAtTarget != true) return@LaunchedEffect
        autoFired.value = to + autoStopId
        android.util.Log.i("RahalGo/nav", "وصولٌ تلقائيّ → $to")
        actions.step(to)
    }

    /**
     * **وتسليمُ المعتمد** — البند ١٧.
     *
     * **بعد الفحص وحدَه**: نموذجُ العرض يفحص ثمّ يضع، **والشاشةُ
     * تسلّم.** و`setRoute` تزيد الجيلَ **فتنتهي المجموعةُ بنيويّاً.**
     */
    LaunchedEffect(state.committedRoute) {
        val committed = state.committedRoute ?: return@LaunchedEffect
        // **ولا يُعاد تركيبُ مسارٍ مُركَّب** — **وإعادةُ بناء الشاشة
        // تُعيد تنفيذَ هذا الأثر**، فيقفز الجيلُ (قِيس ٢٠٢٦-٠٨-٢٤:
        // ١←٢ عند العودة من تبويب) **ويُنسى ما قيل فتُعاد التعليماتُ
        // من أوّلها.**
        // **والمقارنةُ بالهُويّة لا بالمرجع** — **والمسارُ يُبنى كائناً
        // جديداً مع كلّ قراءةِ حالة**، فالمرجعُ يختلف والمسارُ هو هو.
        if (navSession.route?.let { it.geometry == committed.geometry } == true) {
            return@LaunchedEffect
        }
        navSession.setRoute(committed)
        // **ويُعلَن أنّ الجيلَ من اختيار السائق** — فلا جلبَ بعده.
        actions.onRouteInstalled(
            navSession.generation,
            routeTarget,
            com.rahalgo.navigation.RouteInstallReason.USER_SELECTION,
        )
        actions.onRouteCommitted()
    }

    Box(Modifier.fillMaxSize()) {
        TripMap(
            // **وأيقوناتُ التطبيق تُمرَّر** — نسخُها تختلف عن نسخِ
            // `:ui`، **فالنقلُ لا يغيّر ما يُرى.** (المرحلة ٠.)
            icons = MarkerIcons(
                driver = R.drawable.ic_moto,
                pickup = R.drawable.ic_store,
                dropoff = R.drawable.ic_pin,
            ),
            driver = state.driver,
            // **وقبل الاستلام تُعرض النقطتان** — بعده تُطفأ نقطة المتجر:
            // **انتهى شأنه منها**، وخريطة فيها ما لم يعد يلزم تشوّش.
            pickup = if (state.step >= TripStep.PICKED_UP) null else state.pickup,
            // ══════════════════════════════════════════════════════════
            // **وموضعُ الزبون لا يُرسم قبل الاستلام**
            // ══════════════════════════════════════════════════════════
            //
            // (قرار المالك ٢٠٢٦-٠٨-١٢: «موقع الزبون ما يلزمنا بالرحلة
            //  القسم الأوّل».)
            //
            // **والرحلةُ طوران، ولكلّ طورٍ وجهةٌ واحدة**: نقطتان على
            // الشاشة تجعلان الكاميرا تتّسع لتضمّهما، **فيصغر الشارعُ
            // الذي يسير فيه الآن** ليُرى مكانٌ لا شأنَ له به بعد.
            dropoff = if (state.step >= TripStep.PICKED_UP) state.dropoff else null,
            // **والزبونُ الآن علامةٌ ثانيةٌ بلونٍ غيرِ الدبّوس** (٢٠٢٦-١٠-١٦) — بعد الاستلام وحدَه.
            customer = if (state.step >= TripStep.PICKED_UP) state.customerLive else null,
            // **ودائرةُ دقّته ونبضُه حوله** (قرارُ المالك ٢٠٢٦-١٠-١٦) — **ودبّوسُ العنوان يبقى
            // ظاهراً كما هو** (`dropoff` أعلاه): يرى السائقُ الاثنين فيعرف أيُّهما الصحيح.
            customerAccuracyM = if (state.step >= TripStep.PICKED_UP) state.liveAccuracyM else null,
            // **والخطُّ المرسومُ هو الطريقُ الذي يُرشد عليه المحرّك** (فحصُ الملاحة
            // ١.٢): كان من نموذج الطلبات فبقي القديمُ بعد إعادة الحساب، **وقُصَّ
            // بتقدّمٍ يُقاس على طريقٍ آخر.**
            route = navSession.route?.geometry?.map { LatLng(it.lat, it.lng) } ?: state.routeLine,
            follow = follow,
            recenter = recenter,
            // **وما تُرسمه الملاحةُ حين تعمل** — وفارغٌ يعني «الخريطةُ
            // كما كانت حرفاً بحرف».
            nav = navSession.render,
            // **والبوصلةُ للواقف والبطيء** — ولا في الرحلة التجريبيّة: الجهازُ لا يتحرّك فيها.
            compass = com.rahalgo.navigation.rememberCompassHeading(
                enabled = navSession.render != null && !navSession.replaying,
            ),
            // **البدائلُ تُرسم ولا يُلاحَ عليها** — البند ٢٨ من ٧.
            alternatives = choiceUi.choicesOrNull?.alternatives.orEmpty().map {
                com.rahalgo.navigation.AltRouteLayer.Drawable(
                    it.routeId, it.route, it.engineDurationS, it.deltaDurationS,
                )
            },
            previewRouteId = choiceUi.previewRouteId,
            // **ولمسُ الخطّ يُعاين ولا يعتمد** — البندان ٢٤ و٢٧.
            // ══════════════════════════════════════════════════════
            // **واللمسُ على الخريطة يبدّل، لا يعاين**
            // ══════════════════════════════════════════════════════
            //
            // **(طلبُ المالك ٢٠٢٦-٠٨-٣١:** «بغوغل ماب يعطيك الطرقَ
            // المتاحة للوصول إلى نفس المكان، **وبمجرّد أن تختار
            // الطريقَ يتغيّر**».)
            //
            // **والبطاقةُ كانت تبدّل باللمسة والخريطةُ لا** — من
            // ضغط الخطَّ رأى لونَه يتغيّر ثمّ لا شيء، **فظنّ أنّ
            // اللمسَ لم يقع.**
            //
            // **والمعاينةُ تسبق الاعتماد لأنّها هي التي تكتبه** —
            // `confirmRoute` تقرأ ما عيّنته `previewRoute`، وكلتاهما
            // كتابةُ حقلٍ لا رحلةُ حال.
            //
            // **ولمسُ المسار الحاليّ لا يفعل شيئاً** — تُرجع
            // `previewRoute` فراغاً فتردّ `confirmRoute` كاذبة،
            // **وهو الصواب: لا تبديلَ إلى ما أنت فيه.**
            onRouteTapped = { routeId ->
                actions.previewRoute(routeId)
                state.driver?.let { driver ->
                    actions.confirmRoute(
                        navSession.generation,
                        routeTarget,
                        driver.latitude,
                        driver.longitude,
                        progressM,
                        navHealthy,
                    )
                }
            },
            modifier = Modifier.fillMaxSize(),
        )

        // ══════════════════════════════════════════════════════════════
        // **ولا شريطَ خطواتٍ فوق الخريطة**
        // ══════════════════════════════════════════════════════════════
        //
        // (قرار المالك ٢٠٢٦-٠٨-١٢: «بالرحلة الشريط العلويّ تبع الرحلة
        //  ألغه».)
        //
        // **وسبعُ خطواتٍ تُقرأ في كلّ نظرة** وهو لا يحتاج منها إلّا
        // واحدة: **ما الذي أفعله الآن** — وهي مكتوبةٌ في الزرّ أسفل
        // الشاشة بلفظها. **والباقي تاريخٌ ومستقبلٌ يزاحمان الخريطة.**
        // ══════════════════════════════════════════════════════════════
        // **وفي النافذة الطافية لا يُعرض إلّا لوحُ الطور**
        // ══════════════════════════════════════════════════════════════
        //
        // (طلبُ المالك ٢٠٢٦-٠٨-٢٤.)
        //
        // **ومربّعٌ من بضعة سنتيمترات لا يتّسع لأزرارٍ ولا لحديث** —
        // **واللمسُ لا يصل نافذةً طافيةً أصلاً**، فزرٌّ فيها خدعةٌ
        // تُضغط ولا تعمل.
        //
        // **والخريطةُ والتعليمةُ التاليةُ هما ما يُقرأ في نظرة.**
        // **ولا لوحَ طورٍ في النافذة الطافية** — (بلاغُ المالك
        // ٢٠٢٦-٠٨-٢٤: «شريط تبع الرحلة لا يلزم أيضاً بالنافذة
        // المصغّرة»). **الخريطةُ وحدَها تقول له طريقَه.**
        // ══════════════════════════════════════════════════════════════
        // **«رحلة تجريبيّة» على شاشة الرحلة نفسِها — نسخُ التجربة وحدَها**
        // ══════════════════════════════════════════════════════════════
        //
        // (قرارُ المالك ٢٠٢٦-١٠-٠٢: «الرحلة التجريبيّة تكون بنفس شاشة الخريطة،
        //  مو نخترع شاشة وأسلوب جديد» — كما في directory-platform.) **نقاطٌ
        // مصنوعةٌ على خطّ الطريق نفسِه بسرعة موتور (٨٫٣ م/ث) تدخل مجرى
        // الملاحة الحقيقيّ** — فيمشي السهمُ وتلحقه الكاميرا وينطق الصوتُ كما
        // لو كان يقود. **والإصدارُ لا يرى الزرّ** (`ReplayLabIsolationTest`).
        // **والرحلةُ التجريبيّةُ تتبع الطريقَ إذا تبدّل** — بديلٌ اختير أو إعادةُ حساب
        // (بلاغُ المالك ٢٠٢٦-١٠-٠٢). تكمل من أقرب نقطةٍ على الجديد إلى موضعها الآن.
        val activeGeometry = navSession.route?.geometry
        LaunchedEffect(navSession.generation) {
            val g = activeGeometry ?: return@LaunchedEffect
            val hereLat = navSession.nav?.lat
            val hereLng = navSession.nav?.lng
            // **وانتهت عند المتجر والتجربةُ مشغولة؟ تبدأ الساقَ الجديدةَ من أوّلها** (٢٠٢٦-١٠-٠٣) —
            // بعد الاستلام يُرسم الطريقُ إلى الزبون فتمشي عليه بلا ضغطة.
            if (!navSession.replaying) {
                // **ولا تُعاد الساقُ نفسُها** (بلاغُ المالك ٢٠٢٦-١٠-٠٣: «وصلت المتجر ولكن عاد الرحلة من
                // البداية») — عند «وصلت المتجر» يُعاد تركيبُ الطريق إلى المتجر نفسِه، **ونهايتُه تحت السهم.**
                // فلا تبدأ إلّا ساقٌ نهايتُها بعيدةٌ عن موضعه — الطريقُ إلى الزبون بعد الاستلام.
                // **والمقارنةُ بنهاية الساق التي مُشيت لا بموضع السهم** — السهمُ يضيع بعد انتهاء
                // الإعادة (قِيس ٢٠٢٦-١٠-٠٣: أُعيدت الساقُ رغم الشرط الأوّل).
                val done = demoLegEnd
                val endFar = done == null ||
                    com.rahalgo.navigation.GpsQuality.metersBetween(
                        done.lat, done.lng, g.last().lat, g.last().lng,
                    ) > 150.0
                if (demoTrip && g.size >= 2 && endFar) {
                    onReplay(com.rahalgo.navigation.ReplayDrive.fixes(g, startMs = System.currentTimeMillis()))
                }
                return@LaunchedEffect
            }
            if (g.size < 2 || hereLat == null || hereLng == null) {
                return@LaunchedEffect
            }
            var best = 0
            var bestD = Double.MAX_VALUE
            for (i in g.indices) {
                val d = com.rahalgo.navigation.GpsQuality.metersBetween(hereLat, hereLng, g[i].lat, g[i].lng)
                if (d < bestD) {
                    bestD = d
                    best = i
                }
            }
            val rest = g.subList(best, g.size)
            if (rest.size >= 2) {
                onReplayRetarget(
                    com.rahalgo.navigation.ReplayDrive.fixes(rest, startMs = System.currentTimeMillis()),
                )
            }
        }
        val replayRoute = navSession.route?.geometry
            ?: state.navRoute?.geometry
            ?: state.routeLine.map { com.rahalgo.navigation.GeoPoint(it.latitude, it.longitude) }
        if (!inPip && replayLabAllowed()) {
            if (navSession.replaying) {
                Text(
                    text = stringResource(R.string.replay_banner),
                    color = Rahal.colors.canvas,
                    style = Rahal.type.label,
                    modifier = Modifier
                        .align(Alignment.BottomCenter)
                        .padding(bottom = Rahal.space.sm)
                        .background(Rahal.colors.ink.copy(alpha = 0.85f), Rahal.shape.sm)
                        .padding(horizontal = Rahal.space.md, vertical = Rahal.space.sm),
                )
            }
        }
        // **ارتفاعُ العمود العلويّ يُقاس** — فيُحجز له مكانٌ فوق العمود السفليّ (الأزرار واللوح)،
        // **ولا يتداخلان على أيّ شاشة** (ملاحظةُ المالك ٢٠٢٦-١١-١٠: زرٌّ فوق خطوات الرحلة،
        // ولافتةٌ مقصوصةٌ خلف الأزرار). **ويُقاس قبل `statusBarsPadding` فيشمل الحشوة.**
        var topColumnPx by remember { mutableIntStateOf(0) }
        if (!inPip) Column(
            Modifier
                .align(Alignment.TopCenter)
                .onSizeChanged { topColumnPx = it.height }
                .statusBarsPadding(),
            horizontalAlignment = Alignment.CenterHorizontally,
        ) {
            // ══════════════════════════════════════════════════════════
            // **لوحُ الطور — إلى أين وكم بقي**
            // ══════════════════════════════════════════════════════════
            //
            // (مواصفة المالك ٢٠٢٦-٠٨-١٢ بصورة: لوحٌ داكنٌ فوق الخريطة
            //  يقول «في الطريق إلى المتجر» وتحته المسافة والدقائق.)
            //
            // **والرحلة طوران**: إلى المتجر ثمّ — بعد الاستلام — إلى
            // الزبون. **ومن لا يعرف في أيّهما هو** يقرأ المسافة ولا
            // يعرف إلى أين هي.
            //
            // **وهو فوق الخريطة لا تحتها**: عينُه على الطريق، **وما
            // يُقرأ في نظرةٍ خاطفةٍ يكون في أعلى الشاشة** حيث لا يحجبه
            // إبهامٌ ولا يُطلب منه أن ينزل بعينه إلى أسفلها.
            // ══════════════════════════════════════════════════════════
            // **لوحُ الرحلة — طورُها ومراحلُها في أرضٍ واحدة**
            // ══════════════════════════════════════════════════════════
            //
            // (مواصفة المالك ٢٠٢٦-٠٨-١٢ بصورة.)
            //
            // **والمراحلُ تبقى والطورُ يغيب**: من وقف عند الباب لا يقرأ
            // «الطريق إلى ابوطيف» ولا مسافةً ولا زمنا — **وهو واقفٌ
            // فيه** — **لكنّه يبقى يريد أن يعرف أين صار من الرحلة.**
            //
            // **وأرضٌ واحدةٌ لهما لا لوحان**: لوحان فوق خريطةٍ يقضمان
            // ثلثَها، **وأحدُهما يختفي فيترك فراغاً معلّقا.**
            // ══════════════════════════════════════════════════════════
            // **ولا سرعةَ في الرأس** (قرارُ المالك ٢٠٢٦-٠٩-٢٩)
            // ══════════════════════════════════════════════════════════
            //
            // **حُذف عرضُ `كم/س` وحدَه** — انظر الشرحَ في `TripPanel`.
            // **ومعه حُذفت نبضةُ الثانية وحسابُ العرض** فلا تُعاد تركيبَ
            // لوحةٍ كلَّ ثانيةٍ لرقمٍ لا يُعرض.
            //
            // **ومنطقُ السرعة الداخليُّ باقٍ ولم يُمسّ**: `SpeedFilter`
            // و`NavigationSession.currentSpeedKmh` و`LastPoint.speedMps`
            // **تُقرأ في توقيت المناورة والصوت والتقدّم وإعادة الحساب.**
            // **والمسافةُ والوقتُ من التقدّم الحيّ** (فحصُ الملاحة ٤.٢) — كانا رقمَي
            // الخادم الثابتين: «١٫٣ كم · ١ د» من القبول إلى الوصول.
            val live = navSession.nav
            // **والوقتُ يتبع سرعتَه ولا يقفز** (`EtaSmoother`).
            val eta = androidx.compose.runtime.remember(order.id) { com.rahalgo.navigation.EtaSmoother() }
            // **ووصل إلى الهدف؟** — كان يُعرض رقمُ الخادم «١٫١ كم» بعد أن انتهى الخطّ (قِيس ٢٠٢٦-١٠-٠٣).
            val arrivedHere = live != null && (live.arrivedAtTarget || live.progress?.arrived == true)
            TripPanel(
                arrived = arrivedHere,
                state = if (live != null && live.remainingM >= 0) {
                    state.copy(
                        routeM = live.remainingM,
                        routeSec = eta.update(
                            live.remainingM, live.remainingSec, live.speedMps,
                            navSession.route?.totalM ?: -1.0,
                        ),
                    )
                } else {
                    state
                },
            )

            // ══════════════════════════════════════════════════════════
            // **ومن يحمل أكثر من طلب يرى محطّاته**
            // ══════════════════════════════════════════════════════════
            //
            // (البند العاشر في قائمة المالك ٢٠٢٦-٠٨-١٢.)
            //
            // **والمعروض هو «التالي»** — والباقي يُضغط فيصير هو التالي:
            // **من حمل ثلاثة ولا يعرف أيّها أوّلا** يقرّر بالحدس، ويقف
            // في الشارع يقلّب.
            if (state.stops.size > 1) {
                StopsRow(stops = state.stops, current = order.id, onPick = actions.pickStop)
            }
            // **وحسابٌ موقوفٌ يُقال فوق الرحلة** (٢٠٢٦-١٠-٠٢) — يُكمل هذا الطلبَ
            // وحدَه، **ولا يُفاجأ بعده بأبوابٍ مغلقةٍ بلا سبب.**
            if (state.suspended) {
                TopNotice(stringResource(R.string.suspended_banner), Rahal.colors.danger)
            }
            // ══════════════════════════════════════════════════════════
            // **الرحلةُ بلا إنترنت** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
            // ══════════════════════════════════════════════════════════
            //
            // **الخريطةُ تُنزَّل قبل الطريق** — لافتةٌ صغيرةٌ حتّى تجهز، لا حاجز.
            if (!OfflineMap.ready && !OfflineMap.failed && (OfflineMap.downloading || MapPackageWorker.tripWanted)) {
                TopNotice(
                    stringResource(
                        R.string.offline_map_trip_banner,
                        OfflineMap.status.name.ifEmpty { stringResource(R.string.offline_map_fallback_region) },
                    ),
                    Rahal.colors.warnTint,
                )
            }
            // **وخطوةٌ تنتظر الشبكة** — تقدّمت الشاشةُ وتُرسَل حين تعود.
            if (state.queued) TopNotice(stringResource(R.string.step_queued), Rahal.colors.warnTint)
            OfflineGuide(state, navSession)
            // ══════════════════════════════════════════════════════════
            // **وموقعُ الزبون المباشر يُقال بكلمة** (قرارُ المالك ٢٠٢٦-١٠-١٦)
            // ══════════════════════════════════════════════════════════
            //
            // **تحوّل الطريقُ إليه؟ يُقال لماذا** — ومن تبع خطّاً لا يذهب إلى الدبّوس بلا
            // سببٍ يظنّ الملاحةَ معطوبة. **وشاخ موقعُه فعاد إلى الدبّوس؟ يُقال كذلك.**
            if (state.step >= TripStep.PICKED_UP) LiveCustomerNotice(state)
            if (state.step >= TripStep.PICKED_UP) LastMetersPanel(state)
            // **«مشكلة» و«الطريق مغلق؟» و«خرائط غوغل» و«موقع الزبون»** أزرارٌ عائمةٌ على يسار الخريطة
            // (`TripFloatActions`، قرارُ المالك ٢٠٢٦-١١-١٢) — لا شيءَ في وسطها.
            // ══════════════════════════════════════════════════════════
            // **وخطأُ الخطوة يُرى ولو طُويت البطاقة** (٢٠٢٦-١٠-٠٢)
            // ══════════════════════════════════════════════════════════
            //
            // **كان يُكتب في البطاقة وحدَها** — ومن طواها ليرى الطريقَ ثمّ سقط
            // وصولٌ تلقائيٌّ أو خطوةٌ **لم يرَ شيئاً، فظنّ أنّها وقعت.** (ولافتةُ
            // العرض تقول خطأها بنفسها.)
            if (!TripCollapse.bottom && state.onRouteOffer == null) {
                if (state.error.isNotEmpty()) {
                    TopNotice(state.error, Rahal.colors.danger)
                } else if (state.notice.isNotEmpty()) {
                    TopNotice(state.notice, Rahal.colors.brand)
                }
            }
        }

        // ══════════════════════════════════════════════════════════════
        // **طلبٌ على طريقك — وأنت ماشٍ**
        // ══════════════════════════════════════════════════════════════
        //
        // (البند الحادي عشر في قائمة المالك ٢٠٢٦-٠٨-١٢.)
        //
        // **والمحرّك يحسبه أصلا** (`orders/sameroute.go`): المتجران خلال
        // ٨٠٠ متر والزبونان خلال ٢٠٠٠ — **فما يصل الطابور وأنت في رحلة
        // هو على طريقك فعلا.**
        //
        // **ولافتةٌ لا شاشة**: يقرؤها بطرف عينه وهو يقود، **ويأخذها أو
        // يتركها — وهو حرّ.**
        // **وأزرارُ الرحلة تُطوى في النافذة الطافية** — انظر أعلاه.
        // **والعمود السفليّ يبدأ تحت العمود العلويّ** — فإن ضاقت الشاشة انكمش اللوحُ (يتمرّر)
        // **ولا يطلع على خطوات الرحلة.**
        if (!inPip) Column(
            Modifier
                .align(Alignment.BottomCenter)
                .padding(top = with(androidx.compose.ui.platform.LocalDensity.current) { topColumnPx.toDp() }),
        ) {
            // ══════════════════════════════════════════════════════════
            // **لوحةُ اختيار المسار** — فوق عناصر التحكّم (البند ٦)
            // ══════════════════════════════════════════════════════════
            //
            // **ولا تُعاد الشاشةُ تصميماً** (البند ٤٠): عنصرٌ مستقلٌّ
            // صغير، **وما تحته لم يُمَسّ.**
            RouteChoicePanel(
                ui = choiceUi,
                onSelect = { actions.previewRoute(it) },
                onConfirm = {
                    val driver = state.driver
                    if (driver != null) {
                        actions.confirmRoute(
                            navSession.generation,
                            routeTarget,
                            driver.latitude,
                            driver.longitude,
                            progressM,
                            navHealthy,
                        )
                    }
                },
            )

            // ══════════════════════════════════════════════════════════
            // **وموضعُها فوق اللوح لا فوق شريط الخطوات**
            // ══════════════════════════════════════════════════════════
            //
            // (شكوى المالك ٢٠٢٦-٠٨-١٣ بلقطةٍ من جهازه: «الرسالةُ بمكانٍ
            //  غير مناسب».)
            //
            // **كانت تحت الشريط العلويّ فتحجب خطواتِ رحلته** — الطورَ
            // الذي هو فيه وما بقي منه. **ومن يقود يقرأ حالَه من هناك.**
            //
            // **والإبهامُ في أسفل الشاشة أصلاً** — على «اشتريتُ الطلب»
            // و«لدي مشكلة». **وقرارٌ عاجلٌ يُطلب في أعلى الشاشة يحتاج
            // يداً تترك المقود.**
            if (state.onRouteOffer != null) {
                OnRouteBanner(
                    offer = state.onRouteOffer,
                    busy = state.busy,
                    // **وجوابُ الضغطة في اللافتة نفسِها** — لا في لوحٍ
                    // مطويٍّ تحتها: **من ضغط ولم يقع شيءٌ يعيد الضغط.**
                    error = state.error,
                    onTake = { actions.takeOffer(state.onRouteOffer.id) },
                    onDismiss = actions.dismissOffer,
                )
            }
            // ══════════════════════════════════════════════════════════
            // **وتعذّرُ التوسيط يُقال بسببه** (`MLW-14`)
            // ══════════════════════════════════════════════════════════
            //
            // **ومن ضغط «موقعي» فاتّسعت الخريطةُ إلى مكانٍ ليس هو
            // ظنّها معطوبة** — **والسببُ أنّ موضعَه لم يصل**، **وأكثرُ
            // ما يكون ذلك بخدمةٍ مطفأة.**
            // **وتشغيلُ الموقع من داخل التطبيق** (قرارُ المالك ٢٠٢٦-١٠-٢١) — نافذةُ غوغل
            // «موافق»، **ومن شغّله من الشريط العلويّ يُلتقَط وحده.**
            com.rahalgo.map.LocationServiceEffect {
                if (locating.problem == com.rahalgo.ui.Locating.Problem.SERVICE_OFF) locating.reset()
            }
            val enableLocation = com.rahalgo.map.rememberLocationEnabler { on -> if (on) locating.reset() }
            locating.problem?.let { why ->
                androidx.compose.material3.Text(
                    text = com.rahalgo.ui.LocatingText.message(hereContext, why),
                    style = Rahal.type.body,
                    color = Rahal.colors.ink,
                    modifier = Modifier
                        .padding(horizontal = Rahal.space.md)
                        .clip(Rahal.shape.md)
                        .background(Rahal.colors.warnTint)
                        .clickable {
                            // **والعلاجُ فعلٌ** — **وخدمةٌ مطفأةٌ
                            // تُفتح صفحتُها، ولا تُفتح صفحةُ التطبيق.**
                            if (why == com.rahalgo.ui.Locating.Problem.SERVICE_OFF) {
                                enableLocation()
                            } else if (com.rahalgo.ui.fixProblem(hereContext, why)) {
                                locating.reset()
                            }
                        }
                        .padding(Rahal.space.md),
                )
            }
            // **«رحلة تجريبيّة» فوق زرّ تحديد الموقع** (طلبُ المالك ٢٠٢٦-١٠-٠٢: «مشان
            // يكون مبيّن») — في نسخ التجربة وحدَها.
            // **وفي الخاصّ قبل الشراء أيضاً** (٢٠٢٦-١٠-٠٣) — لا طريقَ بعد، **فيُشغَّل ويبدأ وحدَه**
            // حين يُرسم الطريقُ إلى الزبون بعد «تم شراء المطلوب».
            val customBeforeRoute = state.order?.kind == "custom" && state.order?.status == "assigned"
            if (replayLabAllowed() &&
                (replayRoute.size >= 2 || navSession.replaying || customBeforeRoute || demoTrip)
            ) {
                Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.CenterEnd) {
                    ReplayButton(
                        running = navSession.replaying || demoTrip,
                        onStart = {
                            if (replayRoute.size >= 2 && !customBeforeRoute) {
                                onReplay(
                                    com.rahalgo.navigation.ReplayDrive.fixes(
                                        replayRoute, startMs = System.currentTimeMillis(),
                                    ),
                                )
                            } else {
                                onArmDemo()
                            }
                        },
                        onStop = { onReplay(emptyList()) },
                    )
                }
            }
            MapButtons(
                onRecenter = {
                    // **ولا يُوسَّط على مجهول** — **والسببُ يُقال
                    // باسمه**: **مطفأةٌ خدمتُه أو لم يصل قياسٌ بعد.**
                    if (state.driver != null) {
                        locating.reset()
                        recenter++
                    } else if (locating.start()) {
                        locating.failed(
                            if (!com.rahalgo.ui.locationServiceEnabled(hereContext)) {
                                Locating.Problem.SERVICE_OFF
                            } else {
                                Locating.Problem.UNAVAILABLE
                            },
                        )
                    }
                },
                onChat = actions.chat,
                // **وحديثُ «لدي توصيلة» مع المتجر** (قرارُ المالك ٢٠٢٦-١١-٢٦) — كان مخفيّاً لأنّ
                // المستلِمَ لا تطبيقَ له؛ **والطرفُ الآن المتجرُ الذي طلبها**، فالزرُّ لكلّ طلب.
                chatting = chat != null,
                chatUnread = chatUnread,
                chatWithStore = state.order?.kind == "merchant_delivery",
                voiceMuted = voiceMuted,
                onVoice = { actions.toggleVoice() },
                start = state.order?.let { o -> { TripFloatActions(o, state, actions) } },
            )

            // ══════════════════════════════════════════════════════════
            // **لا زرَّ «رحلة تجريبيّة» على شاشة الرحلة الحقيقيّة** (قرارُ
            // المالك ٢٠٢٦-٠٩-٢٨)
            // ══════════════════════════════════════════════════════════
            //
            // **حُذف من المسار الذي يبلغه السائق**: لا مدخلَ إعادةٍ على شاشة
            // رحلةٍ حقيقيّة، حتّى في بناء التطوير. **ومحرّكُ الإعادة يبقى في
            // `src/debug` (ReplayTripActivity، يُطلَق بـ`adb` للهندسة)** —
            // مركونٌ ولا يبلغه سائق، والإصدارُ لا يحمله أصلاً.
            // ══════════════════════════════════════════════════════════
            // **والحديث يحلّ محلّ البطاقة ولا يغطّي الشاشة**
            // ══════════════════════════════════════════════════════════
            //
            // (قرار المالك ٢٠٢٦-٠٨-١٢: «الدردشة ما تفتح صفحة لحالها،
            //  تكون عائمة مشان ما تغطّي الخريطة — تضغط الأيقونة تفتح،
            //  تضغط ترجع تختفي».)
            //
            // **وشاشةٌ كاملةٌ تسرق الطريق**: يفتحها وهو على إشارةٍ فلا
            // يرى أين هو، **ويبحث عن باب الرجوع** بيدٍ واحدةٍ على مقود.
            //
            // **والأزرارُ فوقه تبقى** — أيقونةُ الحديث هي البابُ نفسُه:
            // **تُضغط فيُفتح وتُضغط فيُطوى.**
            if (chat != null) {
                ChatSheet(
                    state = chat,
                    actions = chatActions,
                    modifier = Modifier.weight(1f, fill = false),
                    withStore = state.order?.kind == "merchant_delivery",
                )
            } else {
                TripCard(order = order, state = state, actions = actions, modifier = Modifier.weight(1f, fill = false))
            }
        }
    }

    if (state.agreeOpen && roomyWindow()) {
        AgreeDialog(
            // **سلطةُ الأجرة من لقطة الطلب** (Batch 2c) — لا من إعدادٍ عامّ.
            feeSource = order.customFeeSource,
            feeSnapshot = order.customFeeSnapshot,
            driverMayChange = order.customDriverMayChangeFee,
            // **وثمنٌ ينتظر الشراء ليس ثمناً** — فلا تظهر خانتُه في تعديل الأجرة بعد الرفض.
            currentGoods = order.customGoods.takeUnless { order.customGoodsPending },
            // **ودولارُ البضاعة بالسنتات** (٢٠٢٦-١١-٠٩) — يُملأ سلفاً ويبدأ الاختيارُ على «$».
            currentGoodsUsd = order.customGoodsUsd.takeUnless { order.customGoodsPending },
            currentFee = order.customFee,
            // **وبعد رفض الزبون: الاثنان معاً** (قرارُ المالك ٢٠٢٦-١٠-٢١).
            step = when {
                order.customFee == null -> "fee"
                state.agreeEdit -> "both"
                order.quoteRejectedAt != null && order.quoteConfirmedVersion != order.quoteVersion -> "both"
                else -> "goods"
            },
            error = state.agreeError,
            busy = state.busy,
            onConfirm = actions.agree,
            onDismiss = actions.dismissAgree,
        )
    }

    // **«عدّل سعر البضاعة» بعد الاستلام** (قرار المالك ٢٠٢٦-١١-٠٦) — والزبون يوافق.
    if (state.priceEditOpen && roomyWindow()) {
        PriceEditDialog(
            currentGoods = order.customGoods ?: 0L,
            currentGoodsUsd = order.customGoodsUsd,
            error = state.priceEditError,
            busy = state.busy,
            onConfirm = actions.priceEdit,
            onDismiss = actions.dismissPriceEdit,
        )
    }

    // **«طلب تعديل» بالطلب العادي** (قرار المالك ٢٠٢٦-١١-١٠) — والمكتب يوافق.
    if (state.editRequestOpen && roomyWindow()) {
        EditRequestDialog(
            order = order,
            error = state.editRequestError,
            busy = state.busy,
            onSend = actions.sendEditRequest,
            onDismiss = actions.dismissEditRequest,
        )
    }

    // **«اطلب تعديل الأجرة» لطلب الواتساب** (قرار المالك ٢٠٢٦-١١-١٨) — والإدارة توافق.
    if (state.feeRequestOpen && roomyWindow()) {
        FeeRequestDialog(
            currentFee = currentFeeOf(order),
            error = state.feeRequestError,
            busy = state.busy,
            onSend = actions.sendFeeRequest,
            onDismiss = actions.dismissFeeRequest,
        )
    }

    if (state.emergencyOpen && roomyWindow()) {
        EmergencyDialog(
            busy = state.emergencyBusy,
            error = state.emergencyError,
            onConfirm = actions.emergency,
            onRetry = actions.retryEmergency,
            onDismiss = actions.dismissEmergency,
        )
    }

    // **والقائمةُ لا تتبدّل تحت إصبعه** (فحصُ جهاز المالك ٢٠٢٦-١٠-٠٣) — فتحها في الطريق ثمّ
    // سُجّل وصولُه فصارت أسبابُ الباب مكانَ أسباب الطريق وهو يقرأ. **فتُغلق ويُقال له لماذا.**
    val stageNow = state.order?.status.orEmpty()
    val stageChanged = stringResource(R.string.problem_stage_changed)
    LaunchedEffect(stageNow) {
        if (state.failReasons != null && state.problemStatus.isNotEmpty() && stageNow != state.problemStatus) {
            actions.dismissFail()
            com.rahalgo.ui.Flash.ok(stageChanged)
        }
    }
    if (state.failReasons != null && roomyWindow()) {
        FailDialog(
            reasons = state.failReasons,
            status = state.problemStatus,
            loadedAtMs = state.reasonsAtMs,
            error = state.problemError,
            onPick = actions.fail,
            onDismiss = actions.dismissFail,
            onMine = actions.problem,
            onRetry = actions.retryProblem,
        )
    }
}

/**
 * **لافتة «طلب على طريقك».**
 *
 * **ولا تحجب الخريطة** — سطران وزرّان، **ومن ملأ الشاشة بعرضٍ وسائقُه
 * يقود** أجبره على قرارٍ في غير وقته.
 */
@Composable
private fun OnRouteBanner(
    offer: DriverOrder,
    busy: Boolean,
    error: String,
    onTake: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier
            .fillMaxWidth()
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.sm)
            .clip(Rahal.shape.md)
            .background(Rahal.colors.brand)
            .padding(Rahal.space.md),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = stringResource(R.string.trip_on_route),
                color = Color.White,
                fontWeight = FontWeight.Bold,
            )
            // ══════════════════════════════════════════════════════════
            // **وعدّادُ المهلة كما في بطاقة الطلب**
            // ══════════════════════════════════════════════════════════
            //
            // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «يقبل بشكلٍ سريع مع عدّاد وقت».)
            //
            // **والعرضُ ينقضي وإن لم تُعرض مهلتُه** — فمن قرأه ومضى ثمّ
            // عاد ليضغط **وجد الطلبَ ذهب ولم يعرف أنّه كان يسابق.**
            //
            // **وهو العدّادُ نفسُه** (`ui/Countdown.kt`) — لا نسخةٌ
            // ثانيةٌ تفترق في تنسيقها.
            offer.offerExpiresAt?.let {
                Countdown(it, onExpired = onDismiss, onColor = Color.White)
            }
        }
        Spacer(Modifier.height(Rahal.space.xxs))
        Text(
            // **واسمُ المصدر أو «طلب خاصّ»** — لا سطرٌ يبدأ بنقطة.
            // **وأجرتُه هو لا نقدُ الزبون** (٢٠٢٦-١٠-٠٢) — كان يُعرض `cash_due`
            // فيقرأ ما يقبضه للمتجر على أنّه ما يكسبه. **وكما في بطاقة الطلب**:
            // الخاصُّ أجرتُه تُتّفق لاحقاً.
            // **ولا تتكرّر كلمةُ النوع** (ملاحظةُ المالك A6): بلا اسم متجرٍ يُذكر النوعُ مرّةً.
            text = stringResource(kindLabel(offer)) +
                (if (offer.merchantName.isBlank()) "" else " · " + offer.merchantName) +
                " · " + stringResource(R.string.card_fee) + " " +
                when {
                    fixedCustomFee(offer) != null -> money(fixedCustomFee(offer) ?: 0)
                    offer.kind == "custom" -> stringResource(R.string.card_agreed_later)
                    else -> money(offer.deliveryFee)
                } +
                // **والعرضُ يقول «مجانيّة للزبون» قبل أن يقبل** (٢٠٢٦-١٠-٢٦) — والأجرةُ كاملة.
                if (offer.freeWaived > 0) " · " + stringResource(R.string.card_fee_free) else "",
            color = Color.White.copy(alpha = 0.9f),
        )
        Spacer(Modifier.height(Rahal.space.md))
        // ══════════════════════════════════════════════════════════════
        // **«موافق» و«لاحقا» — لا «رفض»**
        // ══════════════════════════════════════════════════════════════
        //
        // (تصحيحُ المالك ٢٠٢٦-٠٨-١٣: «زرُّ خذ واترك يجب أن يكون موافق
        //  ورفض» — **ثمّ ٢٠٢٦-٠٨-١٤: «السائقُ لا علاقة له بالرفض، هو
        //  إمّا يوافق أو يترك الطلبَ لغيره».)**
        //
        // # وهذا الزرُّ لم يكن رفضاً أصلا
        //
        // **و«لاحقاً» تقول ما يقع فعلا** — تُزيح الشريطَ عن الطريق وهو
        // يقود، **والطلبُ لمن يأخذه**: يُقال للخادم فينتقل الدورُ فوراً
        // (٢٠٢٦-١٠-٠٢) — **كان إخفاءً محلّيّاً يُبقي العرضَ عليه مهلتَه كلَّها.**
        //
        // **وفعلٌ واحدٌ باسمين في شاشتين يُقرأ فعلين** — من تعلّم
        // «موافق» في الطلبات يتردّد أمام «خذ الطلب» في الرحلة.
        Row(
            Modifier.fillMaxWidth().height(IntrinsicSize.Min),
            horizontalArrangement = Arrangement.spacedBy(Rahal.space.md),
        ) {
            RahalButton(
                onClick = onTake,
                enabled = !busy,
                tone = Tone.Success,
                modifier = Modifier.weight(1f),
            ) { Text(stringResource(R.string.order_agree)) }
            // **و«لاحقاً» ليست خطراً** — زرٌّ بإطارٍ أبيضَ بلا تعبئة، لا أحمرُ كالحذف.
            com.rahalgo.ui.RahalOutlineButton(
                onClick = onDismiss,
                enabled = !busy,
                tone = com.rahalgo.ui.Tone.OnDark,
                modifier = Modifier.weight(1f).fillMaxHeight(),
            ) { Text(stringResource(R.string.order_later), fontWeight = FontWeight.Bold) }
        }
        // ══════════════════════════════════════════════════════════════
        // **وجوابُ الضغطة تحتها مباشرة**
        // ══════════════════════════════════════════════════════════════
        //
        // (كشفته دورةٌ حقيقيّةٌ على المحاكي ٢٠٢٦-٠٨-١٣: ضُغط «موافق»
        //  فرُدَّ بـ«معك طلبات بعدد حدّك» — **ولم يظهر شيء.**)
        //
        // **والخبرُ كان يُكتب في اللوح السفليّ وهو مطويّ** — فلا يُقرأ
        // إلّا بسحبه. **وجوابٌ يحتاج بحثاً عنه ليس جوابا.**
        if (error.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.sm))
            Text(
                text = error,
                color = Color.White,
                style = Rahal.type.caption,
                fontWeight = FontWeight.Bold,
            )
        }
    }
}

/**
 * **محطّاته حين يحمل أكثر من طلب.**
 *
 * **والحاليّة معلّمة** — وما عداها يُضغط فينتقل إليه.
 */
@Composable
private fun StopsRow(stops: List<Stop>, current: String, onPick: (String) -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .background(Rahal.colors.canvas.copy(alpha = 0.94f))
            .horizontalScroll(rememberScrollState())
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.sm),
        horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm),
    ) {
        for (stop in stops) {
            val now = stop.id == current
            Box(
                modifier = Modifier
                    .clip(Rahal.shape.pill)
                    .background(if (now) Rahal.colors.brand else Rahal.colors.field)
                    .clickable { onPick(stop.id) }
                    .heightIn(min = Rahal.size.touch)
                    .padding(horizontal = Rahal.space.lg),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    text = com.rahalgo.driver.Bidi.isolate("#" + stop.number),
                    color = if (now) Rahal.colors.onBrand else Rahal.colors.inkMuted,
                    style = if (now) Rahal.type.bodyStrong else Rahal.type.body,
                )
            }
        }
    }
}

/** محطّة في قائمة من يحمل أكثر من طلب. */
data class Stop(val id: String, val number: Long)

/**
 * **«الطريق مسكّر؟»** — زرٌّ صغيرٌ ونافذةُ السبب. **والموقعُ من الجهاز**: هو واقفٌ عند المسكَّر.
 */
/**
 * **أزرارُ الرحلة عائمةً على يسار الخريطة** (قرارُ المالك ٢٠٢٦-١١-١٢: «مشكلة والطريق مغلق وخرائط
 * غوغل لازم تكون أزرار عائمة») — كانت صفّاً في اللوح تأكل مكانَ الطلب فيُمرَّر ليُرى.
 * **وبارتفاع عمود اليمين نفسِه** فلا تُقصّ خلف اللوح. **وشروطُ كلٍّ منها كما كانت:**
 * المشكلةُ إلا في مشوار الإرجاع، وموقعُ الزبون بعد الاستلام وحين لا موقعَ حيّ أو شاخ.
 * **وخرائطُ غوغل المحفوظةُ في الجهاز تعمل بلا إنترنت** (٢٠٢٦-١٠-٣٠).
 */
@Composable
private fun TripFloatActions(order: DriverOrder, state: TripState, actions: TripActions) {
    // **«مشكلة» رأسُ العمود بلا كتابة** (قرارُ المالك ٢٠٢٦-١١-١٢)، و«الطريق مغلق» و«خرائط غوغل» شيلتا:
    // «مارح نستعين فيها». **وموقعُ الزبون بعد الاستلام وحين لا موقعَ حيّ أو شاخ.**
    if (!isReturnTrip(order)) {
        MapButton(R.drawable.ic_warning, R.string.trip_problem, { actions.askFail() }, danger = true)
    }
    if (state.step >= TripStep.PICKED_UP && (state.customerLive == null || state.liveStale || state.liveOld) &&
        !order.customerElsewhere
    ) {
        MapButton(R.drawable.ic_pin, R.string.trip_live_request, { actions.requestLive() })
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **لا إنترنت — اتبع الخط** (قرارُ المالك ٢٠٢٦-١٠-٣٠)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **خرج عن الطريق أو سقط حسابُه من جديد وهو بلا شبكة** — يُقال له أن يتبع الخطَّ القديم،
 * **والخطُّ باقٍ** (لا يُمحى بفشل). **ولا طريقَ أصلاً؟** فالخطُّ المستقيمُ ومسافتُه واتّجاهُه.
 */
@Composable
private fun OfflineGuide(state: TripState, nav: com.rahalgo.navigation.NavigationSession) {
    if (com.rahalgo.ui.Net.online && com.rahalgo.ui.Net.reachable) return
    if (state.order == null) return
    val toCustomer = state.step >= TripStep.PICKED_UP
    val head = stringResource(if (toCustomer) R.string.offline_follow_customer else R.string.offline_follow_store)
    if (nav.route != null || state.routeLine.isNotEmpty()) {
        val s = nav.nav
        if (s != null && (s.reroute != com.rahalgo.navigation.RerouteStatus.NONE || s.isOffRoute)) {
            TopNotice(head, Rahal.colors.warnTint)
        }
        return
    }
    val here = state.driver
    val target = if (toCustomer) state.door ?: state.dropoff else state.pickup
    if (here == null || target == null) {
        TopNotice(head, Rahal.colors.warnTint)
        return
    }
    val meters = com.rahalgo.navigation.GpsQuality.metersBetween(
        here.latitude, here.longitude, target.latitude, target.longitude,
    )
    val dirs = androidx.compose.ui.res.stringArrayResource(R.array.compass_dirs)
    val dir = dirs[compassIndex(here.latitude, here.longitude, target.latitude, target.longitude) % dirs.size]
    TopNotice(stringResource(R.string.offline_straight, head, distanceText(meters), dir), Rahal.colors.warnTint)
}

/** **أيُّ الجهات الثماني** — صفرٌ الشمال ثمّ مع عقارب الساعة. */
internal fun compassIndex(fromLat: Double, fromLng: Double, toLat: Double, toLng: Double): Int {
    val p1 = Math.toRadians(fromLat)
    val p2 = Math.toRadians(toLat)
    val dl = Math.toRadians(toLng - fromLng)
    val y = kotlin.math.sin(dl) * kotlin.math.cos(p2)
    val x = kotlin.math.cos(p1) * kotlin.math.sin(p2) - kotlin.math.sin(p1) * kotlin.math.cos(p2) * kotlin.math.cos(dl)
    val deg = (Math.toDegrees(kotlin.math.atan2(y, x)) + 360.0) % 360.0
    return ((deg + 22.5) / 45.0).toInt() % 8
}


/** **سطرُ خبرٍ فوق الخريطة** — يُقرأ ولو طُويت البطاقة. */
/**
 * **لافتةُ موقع الزبون المباشر** — تحوّلٌ إليه أو عودةٌ إلى الدبّوس، **وكم عمرُ نقطته.**
 */
@Composable
private fun LiveCustomerNotice(state: TripState) {
    // **«اطلب موقع الزبون المباشر»** (قرارُ المالك ٢٠٢٦-١٠-٢١) — حين لا موقعَ حيٌّ منه:
    // يُسأل الزبونُ ثانيةً وإن رفض أوّلَ مرّة. **والخادمُ يحدّه** (ثلاثٌ ودقيقتان).
    when {
        // **«الطلب لشخص تاني»** (قرارُ المالك ٢٠٢٦-١١-٢٤) — الزبونُ قال إنّه مو بعنوان التوصيل.
        state.order?.customerElsewhere == true ->
            TopNotice(stringResource(R.string.trip_customer_elsewhere), Rahal.colors.ink)
        state.liveSwitched -> TopNotice(stringResource(R.string.trip_live_switched), Rahal.colors.success)
        state.liveStale -> TopNotice(stringResource(R.string.trip_live_stale), Rahal.colors.ink)
        // **«الزبون ما شارك موقعو»** (قرارُ المالك ٢٠٢٦-١١-١٨: «لازم يوصلنا موقع مباشر») — بعد الاستلام
        // وما في ولا نقطة منه: الكابتن بيعرف يطلبو (📍) أو يتصل، **والمحرّك عم يذكّر الزبون لحاله.**
        state.step >= TripStep.PICKED_UP && state.customerLive == null && state.customerOnApp ->
            TopNotice(stringResource(R.string.trip_live_none), Rahal.colors.ink)
    }
    if (state.customerLive != null && state.liveAgeSec >= 0) {
        val age = if (state.liveAgeSec < 60) {
            stringResource(R.string.trip_live_age_sec, state.liveAgeSec)
        } else {
            stringResource(R.string.trip_live_age_min, state.liveAgeSec / 60)
        }
        // **«الزبون ضمن X م · قبل Y ث»** (قرارُ المالك ٢٠٢٦-١٠-١٦) — **والتقريبيُّ يُقال عنه
        // «موقع تقريبي»**: يُرى ولا يتحوّل إليه الطريق، فلا يظنّ السائقُ الملاحةَ معطوبة.
        val within = state.liveAccuracyM?.let { kotlin.math.ceil(it).toLong().coerceAtLeast(1L) }
        // **وآخرُ موقعٍ معروف** (قرارُ المالك ٢٠٢٦-١٢-٠١) — يُقال «آخر موقع للزبون قبل كذا» بالرماديّ،
        // فيعرف الكابتنُ أنّه ليس محدَّثاً (نتُّه انقطع أو سكّر التطبيق).
        val line = when {
            state.liveOld -> stringResource(R.string.trip_live_last, age)
            within != null -> stringResource(R.string.trip_live_within, within, age)
            else -> stringResource(R.string.trip_live_now, age)
        }
        Text(
            text = if (state.livePrecise) line else line + stringResource(R.string.trip_live_approx),
            color = onGround(if (state.liveOld) Rahal.colors.inkMuted else Rahal.colors.success),
            style = Rahal.type.label,
            fontWeight = FontWeight.Bold,
            modifier = Modifier
                .padding(vertical = Rahal.space.xs)
                .clip(Rahal.shape.sm)
                .background(if (state.liveOld) Rahal.colors.inkMuted else Rahal.colors.success)
                .padding(horizontal = Rahal.space.md, vertical = Rahal.space.sm),
        )
    }
}


/**
 * **لوحةُ «آخر الطريق»** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — حين يقترب الكابتنُ من الباب أكثرَ من `panel_m` (إعدادُ اللوحة،
 * ١٥٠ م افتراضاً): بُعدُه عن الباب (المحفوظ أو المتعلَّم أو الدبّوس)، وأقربُ معلمٍ معتمد، والعنوانُ وملاحظتُه.
 * **وتحذيرُ «الدبّوس مشكوك فيه» يظهر من بعد الاستلام قبل أن يصل.**
 */
@Composable
private fun LastMetersPanel(state: TripState) {
    val order = state.order ?: return
    val mp = order.mapPrecision ?: return
    if (mp.pinDoubtful) TopNotice(stringResource(R.string.trip_pin_doubtful), Rahal.colors.warnTint)
    val drv = state.driver ?: return
    val door = state.door ?: return
    val d = FloatArray(1)
    android.location.Location.distanceBetween(drv.latitude, drv.longitude, door.latitude, door.longitude, d)
    val m = d[0].toInt()
    if (m > mp.panelM) return
    val doorLine = when (mp.doorSource) {
        "saved" -> stringResource(R.string.trip_last_door_saved, m)
        "learned" -> stringResource(R.string.trip_last_door_learned, m)
        else -> stringResource(R.string.trip_last_door_pin, m)
    }
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.xs)
            .clip(Rahal.shape.md)
            .background(Rahal.colors.brand)
            .padding(Rahal.space.md),
    ) {
        val on = onGround(Rahal.colors.brand)
        Text(stringResource(R.string.trip_last_title, m), color = on, style = Rahal.type.headline, fontWeight = FontWeight.Bold)
        Text(doorLine, color = on, style = Rahal.type.body)
        if (mp.landmarkName.isNotBlank() && mp.landmarkM != null) {
            Text(stringResource(R.string.trip_last_landmark, mp.landmarkName, mp.landmarkM!!.toInt()), color = on, style = Rahal.type.body)
        }
        if (order.addressText.isNotBlank()) Text(cleanAddress(order.addressText), color = on, style = Rahal.type.body)
        if (order.parcelNote.isNotBlank()) Text(stringResource(R.string.trip_last_note, order.parcelNote), color = on, style = Rahal.type.body)
    }
}
@Composable
internal fun TopNotice(text: String, ground: Color) {
    Text(
        text = text,
        // **ولونُ الكتابة من الأرض** — الأبيضُ على `ink` الغامقة (شبهُ أبيض) لا يُقرأ،
        // ولا على الأخضر والأحمر والسماويّ المرفوعة فيها.
        color = onGround(ground),
        fontWeight = FontWeight.Bold,
        style = Rahal.type.body,
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.xs)
            .clip(Rahal.shape.md)
            .background(ground)
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.md),
    )
}

/**
 * **ما يُكتب فوق أرضٍ ملوّنة** — غامقٌ على الفاتح، وأبيضُ على الغامق.
 */
@Composable
internal fun onGround(ground: Color): Color =
    if (ground.luminance() > 0.3f) Rahal.colors.onLight else Rahal.colors.onPanel

/**
 * **حبّةُ فعلٍ فوق الخريطة** — بارتفاعٍ يُضغط وهو يقود (٤٤dp على الأقلّ).
 */
@Composable
private fun MapPill(
    text: String,
    ground: Color,
    modifier: Modifier = Modifier,
    onClick: (() -> Unit)? = null,
) {
    Box(
        modifier = modifier
            .clip(Rahal.shape.sm)
            .background(ground)
            .then(if (onClick != null) Modifier.clickable(onClick = onClick) else Modifier)
            .heightIn(min = Rahal.size.touch)
            .padding(horizontal = Rahal.space.md),
        contentAlignment = Alignment.Center,
    ) {
        Text(
            text = text,
            color = onGround(ground),
            style = Rahal.type.label,
            fontWeight = FontWeight.Bold,
            modifier = Modifier.padding(vertical = Rahal.space.sm),
        )
    }
}

/**
 * **البطاقة السفليّة.**
 *
 * **وما يقرّر به السائق أوّلا**: إلى أين يذهب الآن، وكم يقبض.
 */
@Composable
private fun TripCard(
    order: DriverOrder,
    state: TripState,
    actions: TripActions,
    modifier: Modifier = Modifier,
) {
    // ══════════════════════════════════════════════════════════════════
    // **والبطاقةُ تُطوى وتُسحب**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢: «الكرت السفليّ لازم يكون قابل للطيّ —
    //  السائق يسحبه وقت يلزمه، لأنّه ما في شي يلزم غير وقت بدّو يسلّم
    //  الزبون».)
    //
    // **وهو يقود**: العنوانُ والمبلغُ خبرٌ لا فعلَ عليه الآن، **والخريطةُ
    // هي ما يقرّر بها.** فتُطوى البطاقةُ إلى سطرٍ واحد.
    //
    // # وتنفتح بنفسها عند الوقوف
    //
    // **وحين يصل يحتاجها كلَّها في اللحظة نفسِها**: العنوانُ ليجد الباب،
    // والمبلغُ ليقبض، والأزرارُ ليُنهي. **ومن طُلب منه أن يسحبها وهو
    // واقفٌ أمام الزبون** يسحبها بيدٍ ويحمل الكيسَ بالأخرى.
    //
    // **ويبقى السحبُ بيده**: من أراد العنوانَ وهو في الطريق سحبها،
    // **وآليّةٌ لا يملك أحدٌ تجاوزَها** تُقرأ عنادا.
    // ══════════════════════════════════════════════════════════════════
    // **وحالٌ واحدةٌ للبطاقة — لا حالان**
    // ══════════════════════════════════════════════════════════════════
    //
    // **وفصلتُ المقبضَ عن `expanded` بالأمس** — فصار المقبضُ يطوي
    // الأزرارَ والتبويبات، **و`expanded` لا يفتحها أحد**: تبقى مغلقةً
    // إلّا عند باب المتجر أو باب الزبون. **فاختفت أزرارُ المرحلة عن
    // طلبٍ مُسنَد.**
    //
    // **ومقبضٌ واحدٌ يقود شيئاً واحداً** — وحالان لبطاقةٍ واحدةٍ
    // تفترقان.
    val expanded = TripCollapse.bottom

    // **ومشوارُ الإرجاع بطاقتُه وحدَه** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — وجهةٌ وزرٌّ واحد.
    if (isReturnTrip(order)) {
        ReturnCard(order = order, state = state, actions = actions, modifier = modifier)
        return
    }

    // **نافذةُ العمولة** (قرارُ المالك ٢٠٢٦-١١-٢٢) — مرّة لكلّ متجرٍ بكلّ طلب (`CommissionNotice`).
    CommissionNotice(order)

    Column(
        modifier
            .fillMaxWidth()
            .clip(Rahal.shape.sheet)
            .background(Rahal.colors.canvas)
            // **والسحبُ على البطاقة كلِّها لا على المقبض وحدَه** —
            // **ومقبضٌ بعرض إصبعين** يُخطئه من يقود.
            .pointerInput(Unit) {
                detectVerticalDragGestures { _, dy ->
                    // **والسحبُ يطوي البطاقةَ كلَّها** — (طلبُ المالك
                    // ٢٠٢٦-٠٩-٠١): معها الأزرارُ وشريطُ التبويبات،
                    // **لتكون شاشةً كبيرةً للخرائط.**
                    if (dy > 6f) TripCollapse.bottom = false
                    if (dy < -6f) TripCollapse.bottom = true
                }
            }
            .padding(horizontal = Rahal.space.lg, vertical = Rahal.space.md),
    ) {
        // **ومقبضٌ يُرى** — شريطٌ رماديٌّ يقول «هذه تُسحب»، **وبطاقةٌ
        // تُسحب ولا تقول** لا يعرف أحدٌ أنّها تُسحب.
        Box(
            Modifier
                .align(Alignment.CenterHorizontally)
                .clip(Rahal.shape.pill)
                .background(Rahal.colors.inkMuted.copy(alpha = 0.35f))
                .size(width = 44.dp, height = 5.dp)
                .clickable { TripCollapse.bottom = !TripCollapse.bottom },
        )
        Spacer(Modifier.height(Rahal.space.md))

        // ══════════════════════════════════════════════════════════════
        // **الطلبُ الخاصّ على خطوتين** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — الأجرةُ ثمّ (في المشتريات)
        // ثمنُ البضاعة، والزبونُ يوافق على كلٍّ. **والشراءُ بعدهما وحدَهما.**
        // ══════════════════════════════════════════════════════════════
        val customOpen = order.kind == "custom" && order.status == "assigned"
        val feeDone = order.customFee != null
        val quoteOk = feeDone && order.quoteConfirmedVersion == order.quoteVersion
        val needGoods = customOpen && order.customGoodsPending
        val buyBlocked = customOpen && (!feeDone || !quoteOk || needGoods)
        // **وطلبُ المحطّات: الفعلُ لمحطّةٍ بعينها** إلى أن يصير الطلبُ `picked_up` — ثمّ «في الطريق للزبون».
        val multiNext = multiStopNext(order)
        val activeStop = currentStop(order)
        val next = if (isMultiStop(order) && (order.status == "assigned" || order.status == "at_pickup")) {
            multiNext
        } else {
            nextAction(order.status, order.kind == "custom", isFetch(order))
        }
        // **واسمُ الزرّ بنوع الطلب** — «استلمت الأمانة» أو «تم شراء المطلوب».
        val nextLabelText: String? = if (multiNext != null && activeStop != null) {
            stopButtonText(activeStop, multiNext.status)
        } else {
            null
        }
        val nextLabel = when {
            next == null -> 0
            order.kind == "custom" && next.status == "picked_up" ->
                if (order.customMode == "amanah") R.string.step_bought_amanah else R.string.step_bought_purchase
            else -> next.label
        }
        // **و«وصلت المتجر» و«وصلت الزبون» ظاهران دائماً** (قرارُ المالك ٢٠٢٦-١٠-١٢:
        // «صار عندنا كود تسليم والموقع بالرقة مو دقيق زيادة… خليهن ظاهرات والسائق
        // يقدر يستخدمهم يدوي، وبنفس الوقت وقت يوصل ينقبلو بشكل تلقائي»). كان الزرُّ
        // باهتاً حتّى يقرب (٢٠٢٦-١٠-٠٢) — **والضغطُ التلقائيُّ عند الوجهة باقٍ**
        // (`OrdersViewModel.watchArrival`).
        val arriveLater =
            // **ولا «استلمت الطلب» وقرارُ المتجر بيد الإدارة** (٢٠٢٦-١٠-٠٣).
            state.awaitingOffice && next?.status == "picked_up"
        // **«إحضار»: لا «استلمت» قبل أن يوافق المتجرُ على المبلغ** (قرارُ المالك ٢٠٢٦-١٠-١٦).
        val fetchStep = fetchAmountStep(order)
        val fetchBlocked = next?.status == "picked_up" && fetchBlocksPickup(order)
        // **ولا «تم التسليم» والسعر الجديد بانتظار الزبون** (قرار المالك ٢٠٢٦-١١-٠٦) — المحرّك يمنعه أصلاً.
        val priceBlocked = next?.status == "delivered" && priceEditBlocksDelivery(order)
        // **ولا «تم التسليم» وطلب التعديل بانتظار المكتب** (قرار المالك ٢٠٢٦-١١-١٠) — الزرّ معطّل بنصّه، والمحرّك يمنعه أصلاً.
        val editBlocked = next?.status == "delivered" && editRequestBlocksDelivery(order, state.editRequest)
        val editBlockedText = stringResource(R.string.edit_req_deliver_blocked)
        var fetchOpen by remember(order.id) { mutableStateOf(false) }
        if (fetchOpen && roomyWindow()) {
            FetchAmountDialog(
                estimate = order.collectAmount,
                current = order.fetchAmount.takeIf { fetchStep == FetchAmountStep.REJECTED },
                currency = order.amountCurrency,
                busy = state.busy,
                onConfirm = { amount, cur ->
                    fetchOpen = false
                    actions.fetchAmount(amount, cur)
                },
                onDismiss = { fetchOpen = false },
                whatsApp = isWhatsApp(order),
            )
        }
        val deliver: () -> Unit = {
            // **والتسليم يمرّ بالصورة إن طلبها المحرّك** — وإلّا
            // ردّ «يلزم إثبات» بعد أن ظنّ صاحبه أنّه أنهى.
            if (state.requirePhoto) actions.capture() else actions.step("delivered")
        }
        // **ولا تسليمَ بلا تأكيدِ المال** (قرارُ المالك ٢٠٢٦-١٠-٠٦: «وقت يعطي سلّمت الطلب لازم
        // تطلعلو رسالة تأكيد في حال كان في قبض… أو تقلّو لقد دفع مسبقاً»).
        var confirmDeliver by remember(order.id) { mutableStateOf(false) }
        // ══════════════════════════════════════════════════════════════
        // **«وصلت» بعيداً يُسأل عنه** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «نخليهن يطلعو بشكل عادي
        // بس وقت يكون السائق بعيد عن الموقع نعطي تنبيه هل انت متاكد؟»)
        // ══════════════════════════════════════════════════════════════
        //
        // **و٣٠٠ متر لا أقلّ** — موقعُ الرقّة لا يدقّ أكثر، **فسؤالُ الواصل فعلاً يُتعب
        // ولا يحمي.** والمسافةُ المجهولةُ (`remainingM` سالبة) لا تُسأل.
        var farArrive by remember(order.id) { mutableStateOf<String?>(null) }
        var askCommission by remember(order.id) { mutableStateOf(false) }
        val onNext: () -> Unit = {
            if (next != null) {
                val arriving = next.status == "at_pickup" || next.status == "at_dropoff"
                when {
                    next.status == "delivered" -> confirmDeliver = true
                    // **ولا «استلمت» قبل جواب العمولة** (قرارُ المالك ٢٠٢٦-١٢-٠٢) — والخادمُ يمنعها بلاه.
                    next.status == "picked_up" && order.commissionAsk != null -> askCommission = true
                    arriving && state.remainingM > ARRIVE_FAR_M -> farArrive = next.status
                    else -> actions.step(next.status)
                }
            }
        }
        if (roomyWindow()) farArrive?.let { to ->
            com.rahalgo.ui.ConfirmDialog(
                title = stringResource(R.string.arrive_far_title),
                body = stringResource(R.string.arrive_far_body, dist(state.remainingM)),
                confirm = stringResource(R.string.arrive_far_yes),
                onConfirm = {
                    farArrive = null
                    actions.step(to)
                },
                onDismiss = { farArrive = null },
                danger = false,
            )
        }
        val ask = order.commissionAsk
        if (askCommission && ask != null && roomyWindow()) {
            CommissionAskDialog(
                ask = ask,
                onAnswer = {
                    askCommission = false
                    actions.setCommission(order.id, it)
                    actions.step("picked_up")
                },
                onDismiss = { askCommission = false },
            )
        }
        if (confirmDeliver && roomyWindow()) {
            val due = cashFrom(order, true) == CashFrom.RECIPIENT
            DeliverConfirmDialog(
                due = due,
                amount = money(order.cashDue),
                dueAmount = order.cashDue,
                payShamcash = order.payShamcash,
                who = customerShownName(order.customerName) ?: stringResource(R.string.detail_customer),
                needCode = order.deliveryCodeRequired,
                codeAsk = deliverCodeAskRes(order),
                onConfirm = { code, sham ->
                    confirmDeliver = false
                    actions.setDeliveryCode(code)
                    actions.setShamcash(sham)
                    deliver()
                },
                onDismiss = { confirmDeliver = false },
            )
        }

        // **زرُّ الخطوة يُثبَّت أسفل اللوح ولا يتمرّر** (قرارُ المالك ٢٠٢٦-١١-١٠: «لازم يضل ظاهر
        // دائماً»). **وكان وسطَ قائمةٍ طويلةٍ فيُقصّ خلف شريط التنقّل.** وأفعالُ المرحلة كلُّها هنا:
        // استلام/وصول/تسليم، وتوثيق الثمن، وكتابة المبلغ — **وواحدٌ منها فقط يظهر في كلّ حال.**
        // **وما يبقى في القائمة المتمرّرة ثانويٌّ** (سحب الطلب، التعديل، الاتصال).
        val awaitingConfirm = customOpen && feeDone && !quoteOk
        val rejected = awaitingConfirm && order.quoteRejectedAt != null
        val primary: (@Composable () -> Unit)? = when {
            fetchBlocked -> if (fetchStep != FetchAmountStep.WAITING) {
                {
                    TripPrimary(
                        label = if (isWhatsApp(order)) R.string.wa_goods_button else R.string.fetch_amount_button,
                        onClick = { fetchOpen = true },
                        enabled = !state.busy,
                        busy = state.busy,
                    )
                }
            } else {
                null
            }
            customOpen && (!feeDone || (needGoods && quoteOk)) -> {
                {
                    TripPrimary(
                        label = if (!feeDone) R.string.agree_fee_button else R.string.agree_goods_button,
                        onClick = actions.askAgree,
                        enabled = !state.busy,
                        busy = false,
                    )
                }
            }
            rejected -> {
                {
                    TripPrimary(
                        label = R.string.agree_edit_button,
                        onClick = actions.askAgree,
                        enabled = !state.busy,
                        busy = false,
                    )
                }
            }
            next != null && !awaitingConfirm && !priceBlocked -> {
                {
                    // **وقبل الوصول يُرى الزرُّ باهتاً لا غائباً.** **وقيد موافقة المكتب يُقال سببُه فيه.**
                    TripPrimary(
                        label = nextLabel,
                        onClick = onNext,
                        enabled = !state.busy && !arriveLater && !editBlocked,
                        busy = state.busy,
                        text = if (editBlocked) editBlockedText else nextLabelText,
                    )
                }
            }
            else -> null
        }

        // **سقفُ القائمة المتمرّرة** — حتّى يبقى للخريطة نصيب، **وتحته يتمرّر.**
        // **ونصفُ الشاشة لا خُمساها** (قرارُ المالك ٢٠٢٦-١١-١٢: «الطلب لسا يعمل سكرول») — والخريطةُ تبقى بنصفها.
        val scrollCap = (androidx.compose.ui.platform.LocalConfiguration.current.screenHeightDp * 0.5f).dp
        // **وما تحت المقبض يُطوى معه** — والمقبضُ وحدَه يبقى، **فلا
        // يُحبَس صاحبُه عن إعادتها.** **إلّا صفَّ الأزرار وزرَّ الخطوة** (٢٠٢٦-١٠-٠٣): من طوى ليرى
        // الطريقَ لا يُحبَس عن «وصلت» أو «تم التسليم».
        Column(
            Modifier
                .weight(1f, fill = false)
                .heightIn(max = scrollCap)
                .verticalScroll(rememberScrollState()),
        ) {
            if (expanded) {

                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    // **وأيقونةٌ بجانب الاسم** — (قرار المالك ٢٠٢٦-٠٨-١٢).
                    //
                    // **وهي تقول أيَّ طورٍ أنت فيه بلا قراءة**: متجرٌ فأنت
                    // ذاهبٌ إليه، **ودبّوسٌ فالبضاعةُ معك وأنت إلى الزبون.**
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        val toCustomer = state.step >= TripStep.PICKED_UP
                        Icon(
                            painter = painterResource(
                                if (toCustomer) R.drawable.ic_pin else R.drawable.ic_store,
                            ),
                            contentDescription = null,
                            tint = if (toCustomer) Rahal.colors.brand else Rahal.colors.accent,
                            modifier = Modifier.size(Rahal.icon.md),
                        )
                        Spacer(Modifier.size(Rahal.space.sm))
                        Text(
                            // **والعنوان يقول الوجهة الحاليّة** — لا اسم الطلب:
                            // **من قرأ «طيف» وهو في طريقه للزبون** قرأ ما مضى.
                            // **ولا عنوانٌ عاريٌ «زبون»** (المالك ٢٠٢٦-١١-١٠): «التسليم للزبون» مع اسمه إن وُجد،
                            // و«الاستلام من <المتجر>» في ساق المتجر.
                            text = if (toCustomer && order.waAmanah) {
                                // **أمانةُ الواتساب: «سلّمها لـ: <الاسم>»** (قرارُ المالك ٢٠٢٦-١١-١٢).
                                stringResource(
                                    R.string.trip_amanah_deliver_to,
                                    customerShownName(order.customerName) ?: stringResource(R.string.detail_customer),
                                )
                            } else if (toCustomer) {
                                customerShownName(order.customerName)
                                    ?.let { stringResource(R.string.trip_head_deliver_named, it) }
                                    ?: stringResource(R.string.trip_head_deliver)
                            } else if (order.waAmanah) {
                                // **و«استلم الأمانة من: <الاسم>»** قبل الاستلام.
                                stringResource(
                                    R.string.trip_amanah_pickup_from,
                                    com.rahalgo.driver.Bidi.isolate(order.merchantName.ifBlank { "—" }),
                                )
                            } else {
                                // **ولا اسمَ متجرٍ في الخاصّ** — فيُقال ما هو: أمانةٌ أم مشتريات.
                                order.merchantName.takeIf { it.isNotBlank() }
                                    ?.let {
                                        stringResource(
                                            if (order.kind == "custom") R.string.trip_head_buy else R.string.trip_head_pickup,
                                            com.rahalgo.driver.Bidi.isolate(it),
                                        )
                                    }
                                    ?: stringResource(kindLabel(order))
                            },
                            style = Rahal.type.sectionTitle,
                            maxLines = 2,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                    // **ونوعُه بجانب رقمه** (٢٠٢٦-١٠-١٢).
                    Column(horizontalAlignment = Alignment.End) {
                        Text(
                            com.rahalgo.driver.Bidi.isolate("#${order.number}"),
                            color = Rahal.colors.inkMuted,
                            style = Rahal.type.meta,
                        )
                        Spacer(Modifier.height(Rahal.space.xxs))
                        Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(Rahal.space.xxs)) {
                            // **والتجهيزُ شارةٌ لا مربّع** (قرارُ المالك ٢٠٢٦-١١-١٢) — قبل الاستلام وحدَه.
                            if (state.step < TripStep.PICKED_UP && order.kind != "custom" && !isMultiStop(order) && !isFetch(order)) {
                                when (val p = prepState(order)) {
                                    PrepState.Ready -> com.rahalgo.ui.Badge(
                                        text = stringResource(R.string.chip_store_ready),
                                        tone = com.rahalgo.ui.StatusTone.Success,
                                    )
                                    is PrepState.Around -> com.rahalgo.ui.Badge(
                                        text = stringResource(R.string.chip_store_ready_at, p.hhmm),
                                        tone = com.rahalgo.ui.StatusTone.Info,
                                    )
                                    PrepState.Unknown -> Unit
                                }
                            }
                            com.rahalgo.ui.Badge(
                                text = stringResource(kindLabel(order)),
                                tone = com.rahalgo.ui.StatusTone.Warning,
                            )
                        }
                    }
                }

                // ══════════════════════════════════════════════════════════════
                // **البطاقةُ مربّعاتٌ لا أسطرٌ متلاصقة** (قرارُ المالك ٢٠٢٦-١٠-٠٦: «لازم في مربّعات
                // واضحة شقد يستلم وشقد المبلغ وكلشي… كلّو فايت ببعضه»)
                // ══════════════════════════════════════════════════════════════
                //
                // **قالبٌ واحدٌ لكلّ الأطوار**: رأسٌ (الوجهة + الرقم) · مربّعاتُ خبرٍ بأيقونة ·
                // **زرُّ المرحلة بعرض البطاقة** · صفُّ تواصلٍ بأزرارٍ متساوية.
                // **و«لدي مشكلة» قرصٌ أحمرُ عائمٌ فوق الخريطة** (`MapButtons`) — لا هنا.
                // **ورقمُ الزبون لا يصل السائقَ أبداً** — حديثُه قرصٌ عائمٌ كذلك.
                AnimatedVisibility(visible = expanded) {
                    Column(
                        Modifier.fillMaxWidth().padding(top = Rahal.space.md),
                        verticalArrangement = Arrangement.spacedBy(Rahal.space.sm),
                    ) {
                        val pickedUp = state.step >= TripStep.PICKED_UP
                        val cashFrom = cashFrom(order, pickedUp)

                        // **مربّعُ المال أوّلاً بعد الاستلام** — «كم آخذ ومن مَن» بالرقم الكبير.
                        if (pickedUp) {
                            // **وبضاعةُ الدولار تُقبض كاشاً حتّى لو دفعت المحفظةُ الأجرة** (٢٠٢٦-١١-٠٩).
                            val usdCollect = usdCollectText(order)
                            if (cashFrom == CashFrom.RECIPIENT || usdCollect != null) {
                                MoneyBox(
                                    // **«اقبض من الزبون»** — لا «من زبون» (المالك ٢٠٢٦-١١-١٠).
                                    label = stringResource(
                                        R.string.trip_collect_from,
                                        customerShownName(order.customerName) ?: stringResource(R.string.detail_customer),
                                    ),
                                    amount = usdCollect ?: money(order.cashDue),
                                    // **ولونُ «تقبض» واحدٌ في كلّ الشاشات** — أحمرُ كبطاقة الطلب (قرارُ المالك
                                    // ٢٠٢٦-٠٨-١٢: «أحمر يعني اقبض»)، لا برتقاليٌّ هنا وأحمرُ هناك.
                                    tint = CollectTint(),
                                    // **ومن أين الرقم بسطرٍ صغير** (٢٠٢٦-١١-١٢) — بدل مجموع الفاتورة تحته فلا تمرير.
                                    note = if (order.kind == "standard" && usdCollect == null) collectBreakdown(order) else null,
                                )
                                // **والمشترياتُ مفصّلة** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «مشتريات بقيمة 350 اجرة
                                // توصيل 150 مجموع 500»).
                                if (order.kind == "custom" && order.customMode != "amanah" &&
                                    ((order.customGoods ?: 0) > 0 || order.customGoodsUsd != null)
                                ) {
                                    InfoBox(
                                        icon = R.drawable.ic_cash,
                                        text = stringResource(
                                            R.string.trip_goods_line,
                                            order.customGoodsUsd?.let { amountText(it, "USD") } ?: money(order.customGoods ?: 0),
                                        ) + "\n" +
                                            // **والأجرةُ المُعفاة لا تُطالَب** — المربّعُ الكبير يقول
                                            // `cashDue` (البضاعة وحدها)، فالتفصيلُ يطابقه.
                                            if (feePaidFromWallet(order)) {
                                                // **الأجرةُ من محفظة الزبون** (٢٠٢٦-١١-٠٩) — لا تُقبض.
                                                stringResource(R.string.trip_fee_line_wallet)
                                            } else if (order.freeWaived > 0) {
                                                stringResource(R.string.trip_fee_line_free)
                                            } else {
                                                stringResource(R.string.trip_fee_line, money(order.customFee ?: 0))
                                            },
                                        tint = Rahal.colors.accent,
                                    )
                                }
                            } else {
                                if (collectForStore(order) == null) InfoBox(
                                    icon = R.drawable.ic_check_circle,
                                    text = stringResource(R.string.trip_prepaid_note),
                                    tint = Rahal.colors.success,
                                    bold = true,
                                )
                                // **«الكل من المحفظة» بالخاصّ** (قرارُ المالك ٢٠٢٦-١١-٢٠): المشترياتُ من جيبه،
                                // والمكتبُ بيرجعلو ياها («ديون الطلبات») — يعرف قديش.
                                if (order.kind == "custom" && order.customMode != "amanah" &&
                                    ((order.customGoods ?: 0) > 0 || order.customGoodsUsd != null)
                                ) {
                                    InfoBox(
                                        icon = R.drawable.ic_cash,
                                        text = stringResource(
                                            R.string.trip_goods_owed,
                                            order.customGoodsUsd?.let { amountText(it, "USD") } ?: money(order.customGoods ?: 0),
                                        ),
                                        tint = Rahal.colors.accent,
                                    )
                                }
                            }
                            // **إكرامية الزبون** — تصل الكابتنَ عند التسليم من محفظته، لا تُقبض.
                            if (order.tipDriver > 0) {
                                InfoBox(
                                    icon = R.drawable.ic_cash,
                                    text = stringResource(R.string.trip_tip_line, money(order.tipDriver)),
                                    tint = Rahal.colors.success,
                                    bold = true,
                                )
                            }
                            if (order.addressText.isNotBlank()) {
                                InfoBox(icon = R.drawable.ic_pin, text = cleanAddress(order.addressText), tint = Rahal.colors.brand)
                            }
                            // **«خد من المتجر X»** — المكتبُ عدّل الطلبَ بعد الاستلام فنقص حقُّ المتجر، والفرقُ
                            // يسترجعه الكابتنُ من المتجر نفسِه (خطّةُ المال ٢٠٢٦-١١-١٠).
                            order.takeFromStores.forEach { p ->
                                MoneyBox(
                                    label = stringResource(R.string.trip_take_from_store, p.merchantName),
                                    amount = storePayText(p),
                                    tint = Rahal.colors.brand,
                                )
                            }
                            // **والفاتورةُ عند الباب كذلك** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — لمن يسأله «شو بالطلب؟ وقديش؟».
                            // **ومجموعُها في سطر «اقبض»** (قرارُ المالك ٢٠٢٦-١١-١٢: «التسليم للزبون فيه سكرول»).
                            if (order.kind == "standard" && order.items.isNotEmpty()) {
                                InvoiceBox(order, totals = cashFrom != CashFrom.RECIPIENT || usdCollect != null)
                            }
                        } else if (order.kind != "custom") {
                            var paired = false
                            // **وقبل الاستلام: متى يجهز** — بأيقونة ساعة. **ولا «جاهز في المتجر» في
                            // «إحضار»** — يستلم من مكانٍ لا من المتجر (ملاحظةُ المالك ٢٠٢٦-١٠-١٦).
                            // **طلبٌ من عدّة متاجر: كتلةُ المحطّات بدل الجاهزيّة والفاتورة ودفع المتجر** — لكلّ محطّةٍ
                            // حالُها وما تدفعه وأصنافُها وأزرارُها.
                            if (isMultiStop(order)) {
                                StopsBlock(order, activeStop?.merchantId, state.busy) { to, stop -> actions.stopStep(to, stop) }
                            } else {
                            // **وما يستلمه باسمه** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «السائق اصلا مايعرف شو الطلب»).
                            // **والفاتورةُ كاملةً بشكلها الواحد** (قرارُ المالك ٢٠٢٦-١٠-٣٠).
                            // **ومجموعُ الفاتورة يُقال في «اقبض» والعمولة** — فلا يُكرَّر فوقهما (٢٠٢٦-١١-١٢).
                            val single = order.kind == "standard" && order.payMerchants.size <= 1 &&
                                (order.payMerchant > 0 || order.payMerchants.any { isUsd(it.currency) })
                            if (order.items.isNotEmpty()) InvoiceBox(order, totals = !single)
                            // **وكم يدفع للمتجر عند الاستلام** (قرارُ المالك ٢٠٢٦-١٠-١٥) — من سلفة
                            // المكتب، **ولكلّ متجرٍ سطرُه** إن كان الطلبُ من مصدرين.
                            if (order.kind == "standard" && (order.payMerchant > 0 || order.payMerchants.any { isUsd(it.currency) })) {
                                if (order.payMerchants.size > 1) {
                                    order.payMerchants.forEach { p ->
                                        MoneyBox(
                                            label = stringResource(R.string.trip_pay_merchant_named, p.merchantName),
                                            amount = storePayText(p),
                                            tint = Rahal.colors.brand,
                                        )
                                        CutLine(p)
                                    }
                                } else {
                                    // **«ادفع» و«اقبض» بسطرٍ واحد** (قرارُ المالك ٢٠٢٦-١١-١٢) — والعمولةُ تحتهما.
                                    val one = order.payMerchants.firstOrNull()
                                    MoneyPair(
                                        payAmount = if (one != null && isUsd(one.currency)) storePayText(one) else money(order.payMerchant),
                                        collect = order.cashDue,
                                    )
                                    one?.let { CutLine(it) }
                                    paired = true
                                }
                            }
                            // **وطلبُ الواتساب من متجرنا** (النموذج ٢، قرارُ المالك ٢٠٢٦-١١-١٠): يدفع للمتجر الثمنَ
                            // ناقصَ العمولة، **والعمولةُ في صندوقه** — والخادمُ يقول كم (`pay_merchants`).
                            if (order.kind == "merchant_delivery") {
                                order.payMerchants.forEach { p ->
                                    MoneyBox(
                                        label = stringResource(R.string.trip_pay_merchant_named, p.merchantName),
                                        amount = storePayText(p),
                                        tint = Rahal.colors.brand,
                                    )
                                    CutLine(p)
                                }
                            }
                            }
                            // **وكم يقبض عند الباب** — يعرفه قبل أن يمشي. (وفي `MoneyPair` إن سبق.)
                            if (order.kind == "standard" && !paired) {
                                if (order.cashDue > 0) {
                                    MoneyBox(
                                        label = stringResource(R.string.trip_collect_later),
                                        amount = money(order.cashDue),
                                        tint = CollectTint(),
                                    )
                                    // **الزبون اختار يدفع بشام كاش عند الباب** — يعرفه قبل أن يمشي.
                                    if (order.payShamcash) {
                                        InfoBox(
                                            icon = R.drawable.ic_wallet,
                                            text = stringResource(R.string.shamcash_customer_will_pay),
                                            tint = Rahal.colors.accent,
                                            bold = true,
                                        )
                                    }
                                } else if (collectForStore(order) == null) {
                                    // **و«مدفوع مسبقاً» لا يُقال وفي الطلب مبلغٌ يُقبض** (٢٠٢٦-١١-٢٧، أمانة الواتساب).
                                    InfoBox(
                                        icon = R.drawable.ic_check_circle,
                                        text = stringResource(R.string.trip_prepaid_note),
                                        tint = Rahal.colors.success,
                                        bold = true,
                                    )
                                }
                            }
                        }
                        // **و«أنا نقداً» يُقبض من المتجر قبل أن يمضي** — وفي «إحضار» من الشخص عند
                        // مكان الاستلام (٢٠٢٦-١٠-١٥؛ والخادمُ كتب اسمَه في موضع المتجر).
                        if (cashFrom == CashFrom.STORE) {
                            MoneyBox(
                                label = when {
                                    isFetch(order) -> stringResource(R.string.trip_collect_from, order.merchantName)
                                    // **«أبعت أمانة»: من المرسِل وقت تاخدها** (٢٠٢٦-١١-١٩).
                                    isAmanahSend(order) -> stringResource(
                                        R.string.trip_collect_from,
                                        customerShownName(order.customerName) ?: stringResource(R.string.detail_customer),
                                    )
                                    // **أمانةُ الواتساب: من الشخص لا من متجر** (٢٠٢٦-١١-٢٧) — اسمُه في موضع المتجر.
                                    order.origin == "whatsapp" && order.waAmanah ->
                                        stringResource(R.string.trip_collect_from, order.merchantName)
                                    else -> stringResource(R.string.detail_fee_from_store)
                                },
                                amount = money(order.cashDue),
                                tint = CollectTint(),
                            )
                        }
                        // **المستلمُ دفع الأجرةَ من محفظته** («ادفع الأجرة من محفظتي»، قرارُ المالك ٢٠٢٦-١١-٢٨) —
                        // لا يقبض منه شيئاً، **ويُقال له صراحةً** كي لا يطالبه عند الباب.
                        if (order.kind == "merchant_delivery" && order.feePayer == "recipient_wallet") {
                            InfoBox(
                                icon = R.drawable.ic_check_circle,
                                text = stringResource(R.string.card_pay_recipient_wallet),
                                tint = Rahal.colors.success,
                                bold = true,
                            )
                        }
                        // **«ادفع للمتجر X من جيبك، واقبض من المستلم X»** (قرارُ المالك ٢٠٢٦-١٠-١٥) —
                        // خارجَ حساب المنصّة: لا يدخل صندوقَه ولا محفظتَه. **وفي «إحضار» بالعكس** (٢٠٢٦-١٠-١٦).
                        collectForStore(order)?.let { amt ->
                            InfoBox(
                                icon = R.drawable.ic_cash,
                                text = stringResource(collectTextRes(order), orderAmount(order, amt)),
                                tint = Rahal.colors.accent,
                                bold = true,
                            )
                        }
                        // **و«يحمل» قبل الاستلام وحدَه** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢) — بعده هو بيده.
                        // **وطلبُ الواتساب يبقى ما طُلب ظاهراً حتّى التسليم** (المالك ٢٠٢٦-١١-١٠).
                            if (order.parcelNote.isNotEmpty() && (!pickedUp || isWhatsApp(order))) {
                            InfoBox(
                                icon = com.rahalgo.ui.R.drawable.ic_cart,
                                text = stringResource(parcelLabel(order)) + ": " + order.parcelNote,
                                tint = Rahal.colors.brand,
                            )
                        }
                        if (order.driverNote.isNotBlank()) {
                            InfoBox(
                                icon = com.rahalgo.ui.R.drawable.ic_info,
                                text = stringResource(R.string.detail_driver_note) + ": " + order.driverNote,
                                tint = Rahal.colors.brand,
                                bold = true,
                            )
                        }
                        // **وملاحظةُ الزبون للكابتن** (قرارُ المالك ٢٠٢٦-١١-٢٠) — لحتّى التسليم، فـ«رن الجرس»
                        // بتلزم عند الباب.
                        if (order.customerNote.isNotBlank()) {
                            InfoBox(
                                icon = com.rahalgo.ui.R.drawable.ic_info,
                                text = stringResource(R.string.card_customer_note) + ": " + order.customerNote,
                                tint = Rahal.colors.brand,
                                bold = true,
                            )
                        }
                        if (!order.dropoffKnown) {
                            InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.detail_no_point),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                        }
                        // **وأمرُ الإدارة عند الباب** (٢٠٢٦-١٠-٠٢).
                        if (order.doorInstruction == "deliver_now") {
                            InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(
                                    when (order.status) {
                                        "at_dropoff" -> R.string.door_deliver_now
                                        "at_pickup" -> R.string.door_collect
                                        "assigned" -> R.string.door_keep
                                        else -> R.string.door_continue
                                    },
                                ) + if (order.doorNote.isNotBlank()) " — " + order.doorNote else "",
                                // **وأمرُ الإدارة برتقاليٌّ بأيقونته** — يتميّز عن مربّعات الخبر الزرقاء.
                                tint = Rahal.colors.accent,
                                bold = true,
                            )
                        }
                        if (state.notice.isNotEmpty()) {
                            InfoBox(icon = R.drawable.ic_check_circle, text = state.notice, tint = Rahal.colors.brand, bold = true)
                        }

                        // ── الطلبُ الخاصّ: **ما المطلوب** — قبل كلّ شيء (ملاحظةُ المالك ٢٠٢٦-١٠-١٢:
                        // «السائق لا يعرف ماهو الطلب الذي يجب ان يوثق سعره»). كانت البطاقةُ تقول
                        // «اشترِ المطلوب» ولا تقول ما هو — **وهو في قائمة الطلبات وحدَها.**
                        // **وبعد الاستلام يختفي** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢): «بعدما نستلم الأمانة خلص
                        // يختفي المطلوب… يظل شقد بدنا نقبض وعنوانه».
                        if (order.kind == "custom" && order.customRequest.isNotEmpty() && !pickedUp) {
                            com.rahalgo.ui.RahalCard(
                                variant = com.rahalgo.ui.CardVariant.Tinted,
                                tone = com.rahalgo.ui.StatusTone.Warning,
                            ) {
                                Text(
                                    text = stringResource(R.string.card_custom_what),
                                    color = Rahal.colors.inkMuted,
                                    style = Rahal.type.label,
                                )
                                Spacer(Modifier.height(Rahal.space.xxs))
                                Text(
                                    text = order.customRequest,
                                    style = Rahal.type.bodyLarge,
                                    fontWeight = FontWeight.Bold,
                                    color = Rahal.colors.ink,
                                )
                                // **وصورُ قائمة الزبون أو الغرض** (قرارُ المالك ٢٠٢٦-١١-١١).
                                if (order.customPhotos.isNotEmpty()) {
                                    Spacer(Modifier.height(Rahal.space.sm))
                                    com.rahalgo.ui.CustomPhotoStrip(
                                        urls = order.customPhotos,
                                        media = { p -> com.rahalgo.ui.AppCore.get().media(p) },
                                    )
                                }
                            }
                        }

                        // ── الطلبُ الخاصّ: ما وُثّق وما يُنتظر ──────────────────────
                        if (customOpen && feeDone) {
                            val done = buildString {
                                append(stringResource(R.string.agree_fee_done, money(order.customFee ?: 0)))
                                if (order.customMode != "amanah" && !order.customGoodsPending) {
                                    append("\n")
                                    append(
                                        stringResource(
                                            R.string.agree_goods_done,
                                            order.customGoodsUsd?.let { amountText(it, "USD") } ?: money(order.customGoods ?: 0),
                                        ),
                                    )
                                }
                            }
                            InfoBox(icon = R.drawable.ic_check_circle, text = done, tint = Rahal.colors.success)
                        }
                        // **والمشترياتُ من متجرٍ تابع** (قرارُ المالك ٢٠٢٦-١٠-١٥) — يعرف من أين يشتري،
                        // **وبعد توثيق الثمن كم يدفع له: الثمنُ ناقصَ العمولة** (من الخادم لا من هنا).
                        if (customOpen && order.partnerMerchantName.isNotBlank()) {
                            val usdPay = order.payMerchants.firstOrNull { isUsd(it.currency) }
                            // **وليش عم يدفع أقلّ** (قرارُ المالك ٢٠٢٦-١٢-٠١) — سطرُ العمولة نفسُه تحت «ادفع»
                            // كالطلب العاديّ وطلب الواتساب: نسبةُ رحّال غو ومبلغُها من الثمن، من الخادم.
                            if (usdPay != null) {
                                MoneyBox(
                                    label = stringResource(R.string.trip_pay_merchant_named, order.partnerMerchantName),
                                    amount = storePayText(usdPay),
                                    tint = Rahal.colors.brand,
                                )
                                CutLine(usdPay)
                            } else if (order.payMerchant > 0) {
                                MoneyBox(
                                    label = stringResource(R.string.trip_pay_merchant_named, order.partnerMerchantName),
                                    amount = money(order.payMerchant),
                                    tint = Rahal.colors.brand,
                                )
                                order.payMerchants.firstOrNull()?.let { CutLine(it) }
                            } else {
                                InfoBox(
                                    icon = com.rahalgo.ui.R.drawable.ic_cart,
                                    text = stringResource(R.string.trip_partner_store, order.partnerMerchantName),
                                    tint = Rahal.colors.brand,
                                )
                            }
                        }
                        // **رفض الزبونُ السعر** (قرارُ المالك ٢٠٢٦-١٠-٢١) — يُقال له بالأحمر، **وزرُّ
                        // «تعديل السعر» مكانَ الانتظار**: يتّفق معه بالدردشة ثمّ يرسله ثانيةً.
                        if (rejected) {
                            InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.drv_quote_rejected),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                        }
                        val customHint = when {
                            rejected -> ""
                            customOpen && quoteOk && !needGoods -> stringResource(
                                if (order.customMode == "amanah") R.string.drv_customer_confirmed_amanah
                                else R.string.drv_customer_confirmed,
                            )
                            needGoods && quoteOk -> stringResource(R.string.drv_buy_then_document)
                            awaitingConfirm -> stringResource(
                                if (order.customGoodsPending || order.customMode == "amanah") R.string.drv_awaiting_fee
                                else R.string.drv_awaiting_goods,
                            )
                            else -> ""
                        }
                        if (customHint.isNotEmpty()) {
                            Text(
                                customHint,
                                color = if (awaitingConfirm) Rahal.colors.inkMuted else Rahal.colors.success,
                                style = Rahal.type.bodyStrong,
                                textAlign = TextAlign.Center,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }

                        // ── **تعديل ثمن البضاعة بعد الاستلام** (قرار المالك ٢٠٢٦-١١-٠٦) ──
                        val priceStep = priceEditStep(order)
                        when (priceStep) {
                            PriceEditStep.WAITING -> InfoBox(
                                icon = com.rahalgo.ui.R.drawable.ic_time,
                                text = stringResource(R.string.price_edit_waiting, money(order.total)),
                                tint = Rahal.colors.brand,
                                bold = true,
                            )
                            PriceEditStep.REVERTED -> InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.price_edit_reverted),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                            else -> Unit
                        }

                        // ── **«اطلب تعديل الأجرة» لطلب الواتساب** (قرار المالك ٢٠٢٦-١١-١٨) ──
                        when (feeRequestBadge(order, state.feeRequest)) {
                            EditRequestBadge.PENDING -> InfoBox(
                                icon = com.rahalgo.ui.R.drawable.ic_time,
                                text = stringResource(R.string.fee_req_pending, money(state.feeRequest?.fee ?: 0L)),
                                tint = Rahal.colors.brand,
                                bold = true,
                            )
                            EditRequestBadge.REJECTED -> InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.fee_req_rejected, state.feeRequest?.rejectReason.orEmpty()),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                            EditRequestBadge.STALE -> InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.fee_req_stale),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                            else -> Unit
                        }

                        // ── **«قبض المستحقات»** (قرار المالك ٢٠٢٦-١٢-٠٧) — ما بتسلّمه وما بيبقى معك ──
                        order.handover?.let { HandoverCard(it) }

                        // ── **«صاروا طلبين»** (قرار المالك ٢٠٢٦-١٢-٠٦) — الأجرة ما بتزيد لحتى توافق الإدارة ──
                        order.split?.let { sp ->
                            when {
                                sp.manual -> InfoBox(
                                    icon = R.drawable.ic_warning,
                                    text = stringResource(R.string.split_manual),
                                    tint = Rahal.colors.inkMuted,
                                )
                                sp.pending -> {
                                    InfoBox(
                                        icon = com.rahalgo.ui.R.drawable.ic_time,
                                        text = stringResource(R.string.split_pending),
                                        tint = Rahal.colors.brand,
                                        bold = true,
                                    )
                                    com.rahalgo.ui.RahalTextButton(
                                        onClick = actions.undoSplit,
                                        enabled = !state.busy,
                                        modifier = Modifier.fillMaxWidth(),
                                    ) { Text(stringResource(R.string.split_withdraw), fontWeight = FontWeight.Bold) }
                                }
                                sp.fee > 0 -> {
                                    InfoBox(
                                        icon = com.rahalgo.ui.R.drawable.ic_time,
                                        text = stringResource(R.string.split_on, money(sp.fee)),
                                        tint = Rahal.colors.success,
                                        bold = true,
                                    )
                                    com.rahalgo.ui.RahalOutlineButton(
                                        onClick = actions.undoSplit,
                                        enabled = !state.busy,
                                        tone = Tone.Brand,
                                        compact = true,
                                        modifier = Modifier.fillMaxWidth(),
                                    ) { Text(stringResource(R.string.split_undo), style = Rahal.type.button, maxLines = 1) }
                                }
                                else -> com.rahalgo.ui.RahalOutlineButton(
                                    onClick = actions.requestSplit,
                                    enabled = !state.busy,
                                    tone = Tone.Brand,
                                    compact = true,
                                    modifier = Modifier.fillMaxWidth(),
                                ) { Text(stringResource(R.string.split_button), style = Rahal.type.button, maxLines = 1) }
                            }
                        }

                        // ── **طلب تعديل بالطلب العادي** (قرار المالك ٢٠٢٦-١١-١٠) ──
                        when (editRequestBadge(order, state.editRequest)) {
                            EditRequestBadge.PENDING -> {
                                InfoBox(
                                    icon = com.rahalgo.ui.R.drawable.ic_time,
                                    text = stringResource(R.string.edit_req_pending, money(state.editRequest?.newTotal ?: order.total)),
                                    tint = Rahal.colors.brand,
                                    bold = true,
                                )
                                // **والكابتن بيسحب طلبه بنفسه** (قرار المالك ٢٠٢٦-١١-١٠) — بيرجع يقدر يسلّم.
                                com.rahalgo.ui.RahalTextButton(
                                    onClick = actions.withdrawEditRequest,
                                    enabled = !state.busy,
                                    modifier = Modifier.fillMaxWidth(),
                                ) { Text(stringResource(R.string.edit_req_withdraw), fontWeight = FontWeight.Bold) }
                            }
                            EditRequestBadge.REJECTED -> InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.edit_req_rejected, state.editRequest?.rejectReason.orEmpty()),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                            EditRequestBadge.STALE -> InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.edit_req_stale),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                            EditRequestBadge.NONE -> Unit
                        }

                        // ── «إحضار»: المبلغُ الحقيقيُّ وموافقةُ المتجر (قرارُ المالك ٢٠٢٦-١٠-١٦) ──
                        // **بعملة الطلب** (٢٠٢٦-١٠-٢٠) — والدولارُ بالسنتات.
                        val shownAmount = orderAmount(order, order.fetchAmount ?: 0)
                        when (fetchStep) {
                            FetchAmountStep.ENTER -> InfoBox(
                                icon = R.drawable.ic_cash,
                                text = stringResource(if (isWhatsApp(order)) R.string.wa_goods_enter else R.string.fetch_amount_enter),
                                tint = Rahal.colors.accent,
                                bold = true,
                            )
                            FetchAmountStep.REJECTED -> InfoBox(
                                icon = R.drawable.ic_warning,
                                text = stringResource(R.string.fetch_amount_rejected, shownAmount),
                                tint = Rahal.colors.danger,
                                bold = true,
                            )
                            FetchAmountStep.WAITING -> InfoBox(
                                icon = com.rahalgo.ui.R.drawable.ic_time,
                                text = stringResource(R.string.fetch_amount_waiting, shownAmount),
                                tint = Rahal.colors.brand,
                                bold = true,
                            )
                            FetchAmountStep.APPROVED -> InfoBox(
                                icon = R.drawable.ic_check_circle,
                                // **وصفرٌ في طلب الواتساب أمانةٌ بلا ثمن** (قرارُ المالك ٢٠٢٦-١١-٠٨).
                                text = if (isWhatsApp(order) && (order.fetchAmount ?: 0) <= 0) {
                                    stringResource(R.string.wa_goods_amanah_done)
                                } else {
                                    stringResource(
                                        if (isWhatsApp(order)) R.string.wa_goods_done else R.string.fetch_amount_approved,
                                        shownAmount,
                                    )
                                },
                                tint = Rahal.colors.success,
                                bold = true,
                            )
                            FetchAmountStep.NONE -> Unit
                        }

                        // **«تعديل السعر» بطلبه** (المالك ٢٠٢٦-١٠-٢٢) — بعد التوثيق وقبل الاستلام، زرٌّ ثانويٌّ
                        // تحت فعل المرحلة؛ **وبعد رفض الزبون هو الزرُّ الأساسيُّ فوق** فلا يتكرّر.
                        // **وما لا يُعدَّل لا زرَّ له** (المالك ٢٠٢٦-١٠-٢٢: «بالأمانة مافي سعر بضاعة،
                        // وسعر التوصيلة محدد من المنصة مايقدر يبدله السائق») — الأجرةُ تُعدَّل إن لم
                        // تفرضها المنصّة، والثمنُ في المشتريات بعد توثيقه.
                        val feeEditable = !(order.customFeeSource == "admin_defined" && !order.customDriverMayChangeFee)
                        val goodsEditable = order.customMode != "amanah" && !order.customGoodsPending
                        if (customOpen && feeDone && !rejected && (feeEditable || goodsEditable)) {
                            // **أخضرُ ممتلئٌ واضح** (المالك ٢٠٢٦-١٠-٢٢).
                            com.rahalgo.ui.RahalButton(
                                onClick = actions.askEdit,
                                enabled = !state.busy,
                                tone = com.rahalgo.ui.PriceConfirm.Accept,
                                modifier = Modifier.fillMaxWidth(),
                            ) { Text(stringResource(R.string.agree_edit_button), fontWeight = FontWeight.Bold) }
                        }

                        // **«عدّل سعر البضاعة» بعد الاستلام** — زرّ ثانوي تحت فعل المرحلة، والزبون يوافق.
                        if (priceStep == PriceEditStep.CAN_REQUEST || priceStep == PriceEditStep.REVERTED) {
                            com.rahalgo.ui.RahalButton(
                                onClick = actions.askPriceEdit,
                                enabled = !state.busy,
                                tone = com.rahalgo.ui.PriceConfirm.Accept,
                                modifier = Modifier.fillMaxWidth(),
                            ) { Text(stringResource(R.string.price_edit_button), fontWeight = FontWeight.Bold) }
                        }

                        // **«طلب تعديل»** — زرّ ثانوي من القبول لحد التسليم، وطلب جديد بيحلّ محل المعلّق.
                        // («طلب تعديل» بسطر التواصل أدناه — قرارُ المالك ٢٠٢٦-١١-١٢.)
                        // **وطلب الواتساب: تصحيح الثمن بعد الاستلام لحد الباب** — نفس نافذة الثمن.
                        if (whatsAppAmountEditable(order)) {
                            com.rahalgo.ui.RahalButton(
                                onClick = { fetchOpen = true },
                                enabled = !state.busy,
                                tone = com.rahalgo.ui.PriceConfirm.Accept,
                                modifier = Modifier.fillMaxWidth(),
                            ) { Text(stringResource(R.string.wa_goods_edit_button), fontWeight = FontWeight.Bold) }
                        }

                        // ── صفُّ التواصل: أزرارٌ متساوية ────────────────────────────
                        val ctx = LocalContext.current
                        val storePhone = order.merchantPhone?.takeIf {
                            it.isNotBlank() && !pickedUp && (order.kind != "custom" || isOutsideShop(order))
                        }
                        // **متجرٌ غيرُ تابعٍ: اسمُه وعنوانُه بكتلةٍ واحدة** (قرارُ المالك ٢٠٢٦-١١-١٢) —
                        // مشترياتُ «من متجرٍ غير تابع لنا» وطلبُ الواتساب يشتركان فيها؛ والملاحةُ
                        // بزرّ الخريطة من نقطته، والاتّصالُ بالزرّ أدناه.
                        if (isOutsideShop(order) && !pickedUp) {
                            InfoBox(
                                icon = com.rahalgo.ui.R.drawable.ic_cart,
                                text = stringResource(
                                    when {
                                        order.kind == "custom" -> R.string.trip_buy_from
                                        order.waAmanah -> R.string.trip_amanah_pickup_from
                                        else -> R.string.trip_shop_pickup_from
                                    },
                                    com.rahalgo.driver.Bidi.isolate(order.merchantName),
                                ) + (order.pickupAddress.takeIf { it.isNotBlank() }?.let { "\n" + it } ?: ""),
                                tint = Rahal.colors.brand,
                                bold = true,
                            )
                        }
                        // **ورقمُ المستلم بعد الاستلام وحدَه** (قرارُ المالك ٢٠٢٦-١٠-٠٦: «الاتصال ما لازم يطلع… إلا بعد ما
                        // نستلم الطلب من المتجر») — **ولا رقمَ في طلب الواتساب أبداً** (٢٠٢٦-١١-٠٥، البند ٧).
                        val recipient = recipientContactPhone(order, pickedUp)
                        // **وصاحبُ الأمانة قبل الاستلام** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — الزبونُ كتب اسمَه ورقمَه،
                        // **فيتّصل به السائقُ أو يراسله** ليعرف أين الأمانة إن لم يشارك موقعَه.
                        // **و«أبعت أمانة»: المستلِمُ بعد الاستلام** (٢٠٢٦-١١-١٩) — هو اللي بتسلّمه.
                        val send = isAmanahSend(order)
                        // **والاسمُ وحدَه بلا رقم** (قرارُ المالك ٢٠٢٦-١١-٣٠: «الرقم ما لازم يشوفه السائق») —
                        // الخادمُ لا يرسله أصلاً، فلا زرَّ اتّصال؛ والكابتنُ يتّصل بالمكتب.
                        val holderName = order.holderName.takeIf {
                            order.kind == "custom" && order.customMode == "amanah" && it.isNotBlank() && pickedUp == send
                        }
                        if (holderName != null) {
                            Text(
                                stringResource(
                                    if (send) R.string.amanah_recipient_name_line else R.string.amanah_holder_name_line,
                                    holderName,
                                ),
                                color = Rahal.colors.ink,
                                fontWeight = FontWeight.Bold,
                                style = Rahal.type.body,
                            )
                        }
                        val canEdit = canRequestEdit(order)
                        if (storePhone != null || recipient != null || canEdit) {
                            // **«اتصل» و«واتساب» و«طلب تعديل» بسطرٍ واحدٍ صغير** (قرارُ المالك ٢٠٢٦-١١-١٢).
                            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm)) {
                                // **قبل الاستلام: المتجرُ اتّصالاً وواتساب** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — والرأسُ
                                // يقول اسمَه، فيكفي الزرَّ «اتّصل» و«واتساب».
                                if (storePhone != null) {
                                    ContactButton(
                                        icon = com.rahalgo.ui.R.drawable.ic_phone,
                                        label = R.string.contact_call_short,
                                        modifier = Modifier.weight(1f),
                                    ) { dial(ctx, storePhone) }
                                    ContactButton(
                                        icon = com.rahalgo.ui.R.drawable.ic_whatsapp,
                                        label = R.string.contact_wa_short,
                                        modifier = Modifier.weight(1f),
                                    ) { openWhatsApp(ctx, storePhone, "") }
                                }
                                // **«لدي توصيلة»: المستلمُ ليس على التطبيق** (قرارُ المالك ٢٠٢٦-١٠-٠٣) —
                                // اتّصالٌ وواتساب برسالةٍ جاهزة.
                                if (recipient != null) {
                                    // **وفي «إحضار» الوجهةُ المتجرُ نفسُه** — فلا رسالةَ «متجرٌ أرسل لك طلبيّة».
                                    val hello = if (isFetch(order)) "" else stringResource(R.string.recipient_wa_message, order.merchantName)
                                    ContactButton(
                                        icon = com.rahalgo.ui.R.drawable.ic_phone,
                                        label = R.string.contact_call_short,
                                        modifier = Modifier.weight(1f),
                                    ) { dial(ctx, recipient) }
                                    ContactButton(
                                        icon = com.rahalgo.ui.R.drawable.ic_whatsapp,
                                        label = R.string.contact_wa_short,
                                        modifier = Modifier.weight(1f),
                                    ) { openWhatsApp(ctx, recipient, hello) }
                                }
                                // **ولونُ العلامة لا الأخضر** — الأخضرُ لاتّصالٍ وواتساب (المالك ٢٠٢٦-١١-١٠).
                                if (canRequestFee(order)) {
                                    com.rahalgo.ui.RahalOutlineButton(
                                        onClick = actions.askFeeRequest,
                                        enabled = !state.busy,
                                        tone = Tone.Brand,
                                        compact = true,
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Text(stringResource(R.string.fee_req_button), style = Rahal.type.button, maxLines = 1)
                                    }
                                }
                                if (canEdit) {
                                    com.rahalgo.ui.RahalOutlineButton(
                                        onClick = actions.askEditRequest,
                                        enabled = !state.busy,
                                        tone = Tone.Brand,
                                        compact = true,
                                        modifier = Modifier.weight(1f),
                                    ) {
                                        Text(stringResource(R.string.edit_req_button), style = Rahal.type.button, maxLines = 1)
                                    }
                                }
                            }
                        }

                    }
                }
            }
        }

        // **الثابتُ أسفلَ اللوح**: صفُّ الأزرار فوق زرّ الخطوة مباشرةً، **وخطأُ الخطوة بينهما حتّى يُرى
        // ولا يتوارى في القائمة المتمرّرة.**
        Spacer(Modifier.height(Rahal.space.sm))
        if (state.error.isNotEmpty()) {
            Text(
                state.error,
                color = Rahal.colors.danger,
                style = Rahal.type.bodyStrong,
                modifier = Modifier.padding(bottom = Rahal.space.sm),
            )
        }
        primary?.invoke()
    }
}

/** **«وصلت» أبعدَ من هذا يُسأل عنه** — بالمتر (٢٠٢٦-١٠-١٢). */
private const val ARRIVE_FAR_M = 300.0

/**
 * **«رحلة تجريبيّة» لنسخ التصحيح والتجربة وحدَها** (المالك ٢٠٢٦-١١-١٠) — قائمةُ سماحٍ لا منعٍ:
 * **أيُّ نوعِ بناءٍ آخر (إصدارٌ أو غيرُه) لا يراها.** `BuildConfig.BUILD_TYPE == "debug"` أو `"staging"`.
 */
internal fun replayLabAllowed(): Boolean =
    com.rahalgo.driver.BuildConfig.BUILD_TYPE == "debug" || com.rahalgo.driver.BuildConfig.BUILD_TYPE == "staging"

/** **زرُّ المرحلة** — كبيرٌ بعرض البطاقة، وهو ما يُضغط في تسعٍ من عشر. */
@Composable
private fun TripPrimary(label: Int, onClick: () -> Unit, enabled: Boolean, busy: Boolean, text: String? = null) {
    // **زرٌّ ضخمٌ يُضغط بالإبهام وهو على الدرّاجة** (إعادةُ التصميم ٢٠٢٦-١١-١١) — ٥٦ ارتفاعاً
    // وخطُّ عنوان القسم، **ولا يقفز**: الدوّارةُ مكانَ الأيقونة بنفس المقاس.
    RahalButton(
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier.fillMaxWidth().heightIn(min = Rahal.size.touch + Rahal.space.sm),
    ) {
        if (busy) {
            CircularProgressIndicator(Modifier.size(Rahal.icon.md), strokeWidth = Rahal.stroke.focus, color = Rahal.colors.onBrand)
        } else {
            Icon(
                painter = painterResource(R.drawable.ic_check_circle),
                contentDescription = null,
                modifier = Modifier.size(Rahal.icon.md),
            )
            Spacer(Modifier.width(Rahal.space.sm))
            Text(text ?: stringResource(label), style = Rahal.type.sectionTitle, textAlign = TextAlign.Center)
        }
    }
}

/** **لونُ ما يُقبض** — واحدٌ لبطاقة الطلب والرحلة ونافذة التسليم. */
@Composable
private fun CollectTint(): Color = Rahal.colors.danger

/** **مربّعُ خبر** — أيقونةٌ ونصٌّ على أرضٍ بلونِ معناه. */
/** **بطاقةُ «قبض المستحقات»** — عمولةُ المتجر (إن وُجدت) وأجرةُ التوصيل وحصّتُه وحصّةُ المنصّة، وسطرٌ يقول أين تذهب حصّتُه. */
@Composable
private fun HandoverCard(h: com.rahalgo.shared.model.Handover) {
    @Composable
    fun line(label: String, value: Long, strong: Boolean = false) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            Text(label, color = Rahal.colors.inkMuted, style = Rahal.type.caption)
            Text(
                com.rahalgo.driver.Bidi.isolate(money(value)),
                color = if (strong) Rahal.colors.success else Rahal.colors.ink,
                style = Rahal.type.label,
            )
        }
    }
    Column(
        Modifier
            .fillMaxWidth()
            .clip(Rahal.shape.md)
            .background(Rahal.colors.brand.copy(alpha = 0.08f))
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.md),
        verticalArrangement = Arrangement.spacedBy(Rahal.space.xs),
    ) {
        Text(stringResource(R.string.handover_title), color = Rahal.colors.ink, style = Rahal.type.label)
        if (h.storeCommission > 0) line(stringResource(R.string.handover_store_commission), h.storeCommission)
        line(stringResource(R.string.handover_delivery_fee), h.deliveryFee)
        line(stringResource(R.string.handover_my_share), h.driverFee, strong = true)
        line(stringResource(R.string.handover_platform_share), h.platformFeeShare)
        Text(
            stringResource(if (h.keepsFee) R.string.handover_keeps else R.string.handover_wallet),
            color = Rahal.colors.brand,
            style = Rahal.type.caption,
            fontWeight = FontWeight.Bold,
        )
    }
}

@Composable
private fun InfoBox(icon: Int, text: String, tint: Color, bold: Boolean = false) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(Rahal.shape.md)
            .background(tint.copy(alpha = 0.10f))
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.md),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(painter = painterResource(icon), contentDescription = null, tint = tint, modifier = Modifier.size(Rahal.icon.sm))
        Spacer(Modifier.width(Rahal.space.md))
        Text(
            text,
            color = Rahal.colors.ink,
            style = if (bold) Rahal.type.bodyStrong else Rahal.type.body,
            modifier = Modifier.weight(1f),
        )
    }
}

/**
 * **مربّعُ الفاتورة** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — سطرٌ لكلّ عنصرٍ بالقاعدة الواحدة (`InvoiceLines`)،
 * **ثمّ المجموع · التوصيل · (الخصم) · الإجمالي.** وخادمٌ قديمٌ بلا أسعار: الأسطرُ وحدَها كما كانت.
 */
@Composable
private fun InvoiceBox(order: DriverOrder, totals: Boolean = true) {
    val tint = Rahal.colors.brand
    Column(
        Modifier
            .fillMaxWidth()
            .clip(Rahal.shape.md)
            .background(tint.copy(alpha = 0.10f))
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.md),
        verticalArrangement = Arrangement.spacedBy(Rahal.space.sm),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Icon(
                painter = painterResource(com.rahalgo.ui.R.drawable.ic_cart),
                contentDescription = null,
                tint = tint,
                modifier = Modifier.size(Rahal.icon.sm),
            )
            Spacer(Modifier.width(Rahal.space.md))
            Text(
                stringResource(R.string.trip_order_items),
                color = Rahal.colors.ink,
                style = Rahal.type.cardTitle,
            )
        }
        com.rahalgo.ui.InvoiceLines(driverInvoiceLines(order), thumbSize = 44.dp)
        driverInvoiceTotals(order)?.takeIf { totals }?.let { t ->
            RahalDivider()
            com.rahalgo.ui.InvoiceRow(stringResource(R.string.trip_invoice_subtotal), money(t.subtotal))
            com.rahalgo.ui.InvoiceRow(
                stringResource(R.string.trip_invoice_delivery),
                if (t.free) stringResource(R.string.trip_invoice_free) else money(t.delivery),
                amountColor = if (t.free) Rahal.colors.success else Color.Unspecified,
            )
            if (t.discount > 0) {
                com.rahalgo.ui.InvoiceRow(
                    stringResource(R.string.trip_invoice_discount),
                    "- " + money(t.discount),
                    amountColor = Rahal.colors.success,
                )
            }
            com.rahalgo.ui.InvoiceRow(stringResource(R.string.trip_invoice_total), money(t.total), strong = true)
        }
    }
}

/** **مربّعُ المال** — من يُقبض منه، والمبلغُ كبيراً يُقرأ في لمحة. */
@Composable
private fun MoneyBox(label: String, amount: String, tint: Color, note: String? = null) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(Rahal.shape.md)
            .background(tint.copy(alpha = 0.12f))
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.md),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Icon(painter = painterResource(R.drawable.ic_cash), contentDescription = null, tint = tint, modifier = Modifier.size(Rahal.icon.md))
        Spacer(Modifier.width(Rahal.space.md))
        Column(Modifier.weight(1f)) {
            Text(label, color = Rahal.colors.ink, style = Rahal.type.bodyStrong)
            if (!note.isNullOrBlank()) {
                Text(note, color = Rahal.colors.inkMuted, style = Rahal.type.meta)
            }
        }
        Spacer(Modifier.width(Rahal.space.sm))
        Text(
            com.rahalgo.driver.Bidi.isolate(amount),
            color = tint,
            style = Rahal.type.priceLarge,
            maxLines = 1,
            softWrap = false,
        )
    }
}

/** **زرُّ تواصل** — إطارٌ أخضرُ وأيقونة، **وكلُّها بعرضٍ واحد.** */
@Composable
private fun ContactButton(icon: Int, label: Int, modifier: Modifier, onClick: () -> Unit) {
    com.rahalgo.ui.RahalOutlineButton(tone = Tone.Success, compact = true, modifier = modifier, onClick = onClick) {
        Icon(painter = painterResource(icon), contentDescription = null, modifier = Modifier.size(Rahal.icon.sm))
        Spacer(Modifier.width(Rahal.space.xs))
        Text(stringResource(label), style = Rahal.type.button, maxLines = 1, overflow = TextOverflow.Ellipsis, textAlign = TextAlign.Center)
    }
}

/**
 * **«ادفع للمتجر» و«اقبض من الزبون» بسطرٍ واحد** (قرارُ المالك ٢٠٢٦-١١-١٢) — مربّعان متساويان،
 * **والرقمُ كبيرٌ يُقرأ في لمحة.** والمدفوعُ مسبقاً يقول ذلك مكانَ الرقم.
 */
@Composable
private fun MoneyPair(payAmount: String, collect: Long) {
    Row(
        Modifier.fillMaxWidth().height(androidx.compose.foundation.layout.IntrinsicSize.Min),
        horizontalArrangement = Arrangement.spacedBy(Rahal.space.sm),
    ) {
        MoneyTile(stringResource(R.string.trip_pay_merchant), payAmount, Rahal.colors.brand, Modifier.weight(1f).fillMaxHeight())
        if (collect > 0) {
            MoneyTile(stringResource(R.string.trip_collect_customer), money(collect), CollectTint(), Modifier.weight(1f).fillMaxHeight())
        } else {
            MoneyTile(
                stringResource(R.string.trip_collect_customer),
                stringResource(R.string.trip_prepaid_short),
                Rahal.colors.success,
                Modifier.weight(1f).fillMaxHeight(),
            )
        }
    }
}

@Composable
private fun MoneyTile(label: String, amount: String, tint: Color, modifier: Modifier) {
    Column(
        modifier
            .clip(Rahal.shape.md)
            .background(tint.copy(alpha = 0.12f))
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.sm),
        verticalArrangement = Arrangement.spacedBy(Rahal.space.xxs),
    ) {
        Text(label, color = Rahal.colors.ink, style = Rahal.type.meta, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(com.rahalgo.driver.Bidi.isolate(amount), color = tint, style = Rahal.type.priceLarge, maxLines = 1, softWrap = false)
    }
}

/**
 * **ولماذا يدفع للمتجر أقلَّ من فاتورته** (قرارُ المالك ٢٠٢٦-١١-١٢: «مربع صغير للعمولة… ليعرف ليش
 * الخصم من المتجر») — نسبةُ رحّال غو ومبلغُها من الفاتورة، **ودَينُ المتجر المقتطَعُ إن وُجد.**
 * **والأرقامُ من الخادم** (`platform_cut*`) — لا حسبةَ هنا. وخادمٌ قديمٌ بلا عمولة: لا سطر.
 */
@Composable
private fun CutLine(p: com.rahalgo.shared.model.StorePay) {
    if (p.cut <= 0) return
    val fmt = { v: Long -> storePayText(p.copy(amount = v)) }
    val head = p.cutPercent?.let { stringResource(R.string.trip_cut_line, percentText(it), fmt(p.cut), fmt(p.gross)) }
        ?: stringResource(R.string.trip_cut_line_nopct, fmt(p.cut), fmt(p.gross))
    val text = if (p.debtCut > 0) head + " · " + stringResource(R.string.trip_debt_cut, fmt(p.debtCut)) else head
    Text(
        text,
        color = Rahal.colors.inkMuted,
        style = Rahal.type.meta,
        modifier = Modifier
            .fillMaxWidth()
            .clip(Rahal.shape.sm)
            .background(Rahal.colors.field)
            .padding(horizontal = Rahal.space.md, vertical = Rahal.space.xs),
    )
}

/** **«الطلب ٢٥ + التوصيل ١٠٠»** — من مجموع الفاتورة نفسِه (`driverInvoiceTotals`)، وخادمٌ قديمٌ بلا أسعار: لا سطر. */
@Composable
private fun collectBreakdown(order: DriverOrder): String? {
    val t = driverInvoiceTotals(order) ?: return null
    val fee = if (t.free) stringResource(R.string.trip_invoice_free) else money(t.delivery)
    val base = stringResource(R.string.trip_collect_breakdown, money(t.subtotal), fee)
    return if (t.discount > 0) base + " − " + stringResource(R.string.trip_invoice_discount) + " " + money(t.discount) else base
}

/** **«10» لا «10.0»، و«1.5» كما هي.** */
private fun percentText(v: Double): String =
    if (v == Math.floor(v)) v.toLong().toString() else (Math.round(v * 100) / 100.0).toString()

private fun openWhatsApp(ctx: android.content.Context, phone: String, text: String) {
    val q = if (text.isEmpty()) "" else "?text=" + android.net.Uri.encode(text)
    runCatching {
        ctx.startActivity(
            android.content.Intent(android.content.Intent.ACTION_VIEW, android.net.Uri.parse("https://wa.me/" + waNumber(phone) + q)),
        )
    }
}

/**
 * **متجرٌ غيرُ تابعٍ يعرف السائقُ اسمَه** — مشترياتُ «من متجرٍ غير تابع لنا» (خاصٌّ بوضع المشتريات)
 * وطلبُ الواتساب (توصيلةٌ بلا متجرٍ مربوط). الاسمُ من `pickup_name` وعنوانُه ورقمُه ونقطتُه كذلك.
 */
internal fun isOutsideShop(order: DriverOrder): Boolean =
    order.merchantName.isNotBlank() &&
        ((order.kind == "custom" && order.customMode == "purchase" && order.partnerMerchantName.isBlank()) ||
            (order.kind == "merchant_delivery" && order.origin == "whatsapp"))

private fun dial(ctx: android.content.Context, phone: String) {
    runCatching {
        ctx.startActivity(android.content.Intent(android.content.Intent.ACTION_DIAL, android.net.Uri.parse("tel:$phone")))
    }
}

@Composable
private fun NoTrip(onOrders: () -> Unit, delivered: DeliveredSummary? = null) {
    // **حالةٌ فارغةٌ بالقطعة الواحدة** (إعادةُ التصميم ٢٠٢٦-١١-١١) — وملخّصُ آخر تسليمٍ فوقها
    // بطاقةٌ خضراءُ تقول «تمّ» قبل أن يُقرأ رقمُها.
    Column(
        Modifier.fillMaxSize().padding(Rahal.space.gutter),
        verticalArrangement = Arrangement.Center,
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        if (delivered != null) {
            com.rahalgo.ui.RahalCard(
                variant = com.rahalgo.ui.CardVariant.Tinted,
                tone = com.rahalgo.ui.StatusTone.Success,
                padding = Rahal.space.lg,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(
                        painter = painterResource(R.drawable.ic_check_circle),
                        contentDescription = null,
                        tint = Rahal.colors.success,
                        modifier = Modifier.size(Rahal.icon.lg),
                    )
                    Spacer(Modifier.width(Rahal.space.md))
                    Text(
                        text = stringResource(R.string.trip_delivered_summary, delivered.number, money(delivered.fee)),
                        style = Rahal.type.cardTitle,
                        color = Rahal.colors.success,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }
        com.rahalgo.ui.EmptyState(
            title = stringResource(R.string.trip_none),
            line = stringResource(R.string.trip_none_hint),
            icon = R.drawable.ic_trip,
        )
        RahalButton(onClick = onOrders, modifier = Modifier.fillMaxWidth()) {
            Text(stringResource(R.string.nav_orders_all), style = Rahal.type.button)
        }
    }
}

/** **كم بين بحثين عن طريقٍ أفضل** — كغوغل تقريباً. */
private const val BETTER_ROUTE_EVERY_MS = 120_000L

/**
 * **رقمُ واتساب دوليٌّ بلا «+»** — `wa.me` لا يفهم غيرَه. **والمحلّيُّ السوريّ** (`09…`) يصير
 * `9639…`، **والدوليُّ** (`+963…` أو `00963…`) يُنزع رأسُه.
 */
internal fun waNumber(phone: String): String {
    val digits = phone.filter { it.isDigit() }
    return when {
        digits.startsWith("00") -> digits.drop(2)
        digits.startsWith("0") -> "963" + digits.drop(1)
        else -> digits
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **بطاقةُ مشوار الإرجاع** (قرارُ المالك ٢٠٢٦-١٠-٠٣)
 * ══════════════════════════════════════════════════════════════════════
 *
 * **الوجهةُ والعنوانُ وزرٌّ واحد: «سلّمت البضاعة».** لا مالَ يُقبض ولا زبونَ يُتّصل به —
 * الطلبُ أُنهي، **والسائقُ يُرجع البضاعة إلى المكتب أو المتجر.** والزرُّ ظاهرٌ دائماً:
 * **لا وصولَ تلقائيّاً يُنتظر** (المكتبُ قد لا يكون مدبَّساً).
 */
@Composable
private fun ReturnCard(
    order: DriverOrder,
    state: TripState,
    actions: TripActions,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier
            .fillMaxWidth()
            .clip(Rahal.shape.sheet)
            .background(Rahal.colors.canvas)
            .padding(horizontal = Rahal.space.lg, vertical = Rahal.space.md),
    ) {
        Row(
            Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(
                    painter = painterResource(R.drawable.ic_store),
                    contentDescription = null,
                    tint = Rahal.colors.accent,
                    modifier = Modifier.size(Rahal.icon.md),
                )
                Spacer(Modifier.size(Rahal.space.sm))
                Text(
                    text = returnTitle(order),
                    style = Rahal.type.sectionTitle,
                )
            }
            Text(com.rahalgo.driver.Bidi.isolate("#${order.number}"), color = Rahal.colors.inkMuted, style = Rahal.type.meta)
        }
        if (order.addressText.isNotBlank()) {
            Spacer(Modifier.height(Rahal.space.xs))
            Text(text = cleanAddress(order.addressText), color = Rahal.colors.inkMuted, style = Rahal.type.body)
        }
        if (!order.dropoffKnown) {
            Spacer(Modifier.height(Rahal.space.xs))
            Text(text = stringResource(R.string.trip_return_no_point), color = Rahal.colors.inkMuted, style = Rahal.type.body)
        }
        if (state.error.isNotEmpty()) {
            Spacer(Modifier.height(Rahal.space.sm))
            Text(text = state.error, color = Rahal.colors.danger, style = Rahal.type.bodyStrong)
        }
        // **ولا «سلّمت البضاعة»** (قرارُ المالك ٢٠٢٦-١٠-٠٦: «ما في تمّ التسليم، خلص يُعتبر الطلب
        // منتهي») — المشوارُ يُغلق وحدَه عند الوصول إلى المكتب (`watchArrival`). **والزرُّ يبقى
        // للمكتب غير المدبَّس وحدَه** — وإلّا بقي السائقُ معلّقاً بمشوارٍ لا نهايةَ له.
        Spacer(Modifier.height(Rahal.space.md))
        if (!order.dropoffKnown) {
            TripPrimary(
                label = R.string.step_goods_handed,
                onClick = actions.handGoods,
                enabled = !state.busy,
                busy = state.busy,
            )
        }
    }
}

/**
 * **النافذةُ لا تُرسم في النافذة الطافية** (شُهد على الجهاز ٢٠٢٦-١٠-٢١) — من خرج من التطبيق
 * و«هل قبضت المبلغ؟» مفتوحة صارت الرحلةُ نافذةً طافية، **فقيست النافذةُ على ضيقها وبقيت ضيّقةً
 * بعد الرجوع** وغاب منها المبلغُ وخانةُ الكود. **فتُؤجَّل حتّى يعود العرض** — وحالُها محفوظ.
 */
@Composable
internal fun roomyWindow(): Boolean = androidx.compose.ui.platform.LocalConfiguration.current.screenWidthDp >= 300

/** **عنوانُ مشوار الإرجاع** — «أرجِع البضاعة إلى المكتب» أو «… إلى {المتجر}». */
@Composable
internal fun returnTitle(order: DriverOrder): String =
    if (order.returnTo == "store") {
        stringResource(
            R.string.trip_return_store,
            order.returnLabel.ifBlank { stringResource(R.string.trip_return_store_fallback) },
        )
    } else {
        stringResource(R.string.trip_return_office)
    }

/**
 * **تأكيدُ التسليم** — كم يقبض، أو أنّه لا يقبض شيئاً، **قبل أن يُغلق الطلب.**
 * والمبلغُ كبيرٌ يُقرأ في لمحة، **والزرُّ الأساسيُّ بعرض النافذة.**
 */
@Composable
private fun DeliverConfirmDialog(
    due: Boolean,
    amount: String,
    /** **المطلوب من الزبون بالليرة** — شام كاش بأكبر منه بيسأل «متأكد؟». */
    dueAmount: Long,
    /** **الزبون اختار شام كاش** — يبدأ الاختيارُ على «شام كاش» بمبلغ المطلوب، ويقدر الكابتن يغيّره. */
    payShamcash: Boolean = false,
    who: String,
    needCode: Boolean,
    /** **من يُملي الكود** — الزبونُ، أو المتجرُ في «إحضار» (٢٠٢٦-١٠-١٦). */
    codeAsk: Int = R.string.deliver_code_ask,
    /** (كود التسليم، ما قبضه بشام كاش أو `null` للنقد). */
    onConfirm: (String, com.rahalgo.shared.driver.ShamcashPay?) -> Unit,
    onDismiss: () -> Unit,
) {
    var code by remember { mutableStateOf("") }
    // **كيف قبض؟** (قرار المالك 2026-11-10) — نقدٌ افتراضاً، أو شام كاش بمبلغٍ قد يكون جزءاً.
    var sham by remember { mutableStateOf(payShamcash && due) }
    var shamUsd by remember { mutableStateOf(false) }
    var shamText by remember { mutableStateOf(if (payShamcash && due && dueAmount > 0) dueAmount.toString() else "") }
    val payment = shamcashPayload(sham && due, shamUsd, shamText)
    // **مبلغ شام كاش أكبر من المطلوب** (قرار المالك ٢٠٢٦-١١-١٠) — تحذير ويكمّل إذا أكّد؛ والخادم بيقبله ويعلّمه.
    var overAsk by remember { mutableStateOf(false) }
    val ready = (!needCode || code.length == 4) && shamcashReady(sham && due, shamUsd, shamText)
    com.rahalgo.ui.RahalDialog(
        onDismissRequest = onDismiss,
        title = {
            Text(
                stringResource(if (due) R.string.deliver_confirm_due_title else R.string.deliver_confirm_paid_title),
                fontWeight = FontWeight.Bold,
            )
        },
        text = {
            Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                if (due) {
                    Text(stringResource(R.string.deliver_confirm_due_body, who), color = Rahal.colors.inkMuted, style = Rahal.type.body, textAlign = TextAlign.Center)
                    Spacer(Modifier.height(Rahal.space.md))
                    Text(
                        com.rahalgo.driver.Bidi.isolate(amount),
                        color = CollectTint(),
                        style = Rahal.type.display,
                    )
                } else {
                    Text(
                        stringResource(R.string.trip_prepaid_note),
                        color = Rahal.colors.success,
                        fontWeight = FontWeight.Bold,
                        textAlign = TextAlign.Center,
                    )
                }
                if (due && payShamcash) {
                    Spacer(Modifier.height(Rahal.space.sm))
                    Text(
                        stringResource(R.string.shamcash_customer_will_pay),
                        color = Rahal.colors.accent,
                        fontWeight = FontWeight.Bold,
                        textAlign = TextAlign.Center,
                    )
                }
                // **كيف قبضت؟** — والنقدُ بلا شيء يُرسَل (كما كان).
                if (due) ShamcashChoice(
                    sham = sham,
                    onSham = { sham = it },
                    usd = shamUsd,
                    onUsd = { shamUsd = it; shamText = "" },
                    text = shamText,
                    onText = { shamText = it },
                )
                // **كودُ التسليم يمليه الزبون** (قرارُ المالك ٢٠٢٦-١٠-٠٦) — أربعةُ أرقامٍ لا يعرفها غيره.
                if (needCode) {
                    Spacer(Modifier.height(Rahal.space.md))
                    Text(
                        stringResource(codeAsk),
                        fontWeight = FontWeight.Bold,
                        textAlign = TextAlign.Center,
                    )
                    Spacer(Modifier.height(Rahal.space.sm))
                    androidx.compose.material3.OutlinedTextField(
                        value = code,
                        onValueChange = { v -> code = v.filter { it.isDigit() }.take(4) },
                        singleLine = true,
                        textStyle = Rahal.type.headline.copy(
                            textAlign = TextAlign.Center,
                            fontWeight = FontWeight.Bold,
                        ),
                        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(
                            keyboardType = androidx.compose.ui.text.input.KeyboardType.NumberPassword,
                        ),
                        modifier = Modifier.width(180.dp),
                    )
                }
            }
        },
        confirmButton = {
            RahalButton(
                onClick = { if (shamcashExceedsDue(payment, dueAmount)) overAsk = true else onConfirm(code, payment) },
                enabled = ready,
                modifier = Modifier.fillMaxWidth(),
                compact = true,
            ) {
                Text(
                    stringResource(if (due) R.string.deliver_confirm_due_yes else R.string.deliver_confirm_paid_yes),
                    style = Rahal.type.button,
                    maxLines = 1,
                )
            }
        },
        // **وزرُّ الرجوع بإطارٍ كأخيه** — لا نصّاً باهتاً بجانب زرٍّ ممتلئ.
        dismissButton = {
            com.rahalgo.ui.RahalOutlineButton(onClick = onDismiss, modifier = Modifier.fillMaxWidth(), compact = true) {
                Text(stringResource(R.string.act_back), style = Rahal.type.button)
            }
        },
    )
    if (overAsk) {
        com.rahalgo.ui.ConfirmDialog(
            title = stringResource(R.string.shamcash_over_title),
            body = stringResource(R.string.shamcash_over_body),
            confirm = stringResource(R.string.shamcash_over_yes),
            onConfirm = {
                overAsk = false
                onConfirm(code, payment)
            },
            onDismiss = { overAsk = false },
            danger = false,
        )
    }
}
