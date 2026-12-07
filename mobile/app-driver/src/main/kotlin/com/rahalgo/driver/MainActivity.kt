package com.rahalgo.driver

import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.fillMaxWidth
import com.rahalgo.ui.DialogConfirmButton
import androidx.lifecycle.viewmodel.compose.viewModel as vmOf
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.slideInVertically
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.text.style.TextAlign
import com.rahalgo.ui.Avatar
import com.rahalgo.ui.RahalButton
import com.rahalgo.ui.RahalLoader
import android.os.Bundle
import com.rahalgo.driver.location.LocationDisclosure
import com.rahalgo.ui.Crash
import com.rahalgo.ui.AppFrame
import com.rahalgo.ui.AuthGate
import com.rahalgo.ui.ThemeState
import com.rahalgo.design.Rahal
import com.rahalgo.ui.RahalNavTab
import com.rahalgo.ui.rememberOverlay
import com.rahalgo.ui.Overlay
import androidx.compose.foundation.layout.width
import kotlinx.coroutines.launch
import com.rahalgo.driver.menu.MenuScreen
import com.rahalgo.driver.menu.SectionsViewModel
import com.rahalgo.driver.menu.MenuItem
import com.rahalgo.driver.menu.MenuDrawer
import com.rahalgo.ui.PagesViewModel
import com.rahalgo.ui.ChatsScreen
import com.rahalgo.ui.ChatsViewModel
import com.rahalgo.ui.IncentivesScreen
import com.rahalgo.ui.IncentivesViewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import com.rahalgo.ui.HelpRole
import com.rahalgo.ui.PlatformPages
import com.rahalgo.ui.PlatformScreen
import com.rahalgo.ui.knowsKey
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.rememberDrawerState
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import com.rahalgo.driver.history.HistoryViewModel
import com.rahalgo.driver.history.HistoryScreen
import com.rahalgo.ui.WalletViewModel
import com.rahalgo.ui.WalletScreen
import com.rahalgo.driver.rating.RatingViewModel
import com.rahalgo.driver.rating.RatingScreen
import androidx.activity.compose.BackHandler
import com.rahalgo.ui.AccountViewModel
import com.rahalgo.ui.AccountScreen
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.res.stringResource
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.compose.ui.unit.dp
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.compose.material3.Scaffold
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.core.content.ContextCompat
import androidx.core.view.WindowCompat
import com.rahalgo.driver.home.HomeActions
import com.rahalgo.driver.home.HomeScreen
import com.rahalgo.driver.home.HomeViewModel
import com.rahalgo.ui.LastPoint
import com.rahalgo.driver.data.Backend
import com.rahalgo.driver.location.LocationPermission
import com.rahalgo.ui.InboxSheet
import com.rahalgo.ui.TopBar
import com.rahalgo.ui.AuthViewModel
import com.rahalgo.driver.orders.OrdersActions
import com.rahalgo.driver.orders.OrdersScreen
import com.rahalgo.driver.orders.OrdersViewModel
import com.rahalgo.driver.trip.Proof
import com.rahalgo.driver.trip.ChatActions
import com.rahalgo.driver.trip.TripActions
import com.rahalgo.driver.trip.TripScreen
import com.rahalgo.driver.trip.TripState
import com.rahalgo.ui.DrawerGestures

/**
 * ══════════════════════════════════════════════════════════════════════
 * **إقلاع تطبيق السائق**
 * ══════════════════════════════════════════════════════════════════════
 *
 * ```
 * فتحٌ باردٌ  →  شاشةُ النظام  →  حركةُ العلامة  →  الوجهة
 * ```
 *
 * **وشاشةُ النظام قصيرةٌ كما يريدها أندرويد** — لا انتظارَ مصطنعٌ فيها.
 * تُسلَّم فورَ أن يبدأ Compose، ثمّ تعمل الحركةُ في شاشتنا نحن.
 *
 * # وحركةُ الافتتاح لا تتكرّر
 *
 * (طلب المالك: «لا أريد مشاهدة Intro كاملة كل مرة يرجع المستخدم من
 *  الخلفية».)
 *
 * **والحالةُ في الكائن المرافق لا في الشاشة** — فتبقى ما بقيت العمليةُ
 * حيّة. **فإعادةُ بناء الشاشة** (دوران الجهاز · تبدّل اللغة · عودةٌ من
 * الخلفية) **لا تُعيدها**، ولا يراها المستخدمُ إلّا حين يُقلع النظامُ
 * العمليةَ من جديد — وهو معنى «الفتح البارد» بالضبط.
 */
class MainActivity : ComponentActivity() {

    // **والأرقامُ بالأجنبيّة** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — انظر `WesternDigits`.
    override fun attachBaseContext(base: android.content.Context) {
        super.attachBaseContext(com.rahalgo.ui.WesternDigits.wrap(base))
    }


    /**
     * ══════════════════════════════════════════════════════════════════
     * **حالُ النافذة الطافية — تُقرأ في الشاشة**
     * ══════════════════════════════════════════════════════════════════
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-٢٤.)
     */
    val floating = com.rahalgo.driver.trip.FloatingNavState()

    /**
     * ══════════════════════════════════════════════════════════════════
     * **وزرُّ الرجوع في الرحلة يُصغّر ولا يَخرج**
     * ══════════════════════════════════════════════════════════════════
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-٢٤: «زرّ الرجوع بالرحلة يجب أن يصغّر
     *  الخريطة ولا يخرج منها — ربّما شخصٌ ضغط رجوع بالغلط».)
     *
     * **والخروجُ من رحلةٍ تعمل بضغطةٍ خاطئةٍ يترك السائقَ بلا إرشاد**
     * وهو يقود. **والتصغيرُ يبقيه في الملاحة ويعطيه شاشتَه.**
     *
     * **ولا يُمنع الرجوعُ إن لم تكن ملاحةٌ تعمل** — فمن أراد الخروجَ
     * حقّاً يخرج.
     */
    private val backToFloating = object : androidx.activity.OnBackPressedCallback(false) {
        override fun handleOnBackPressed() {
            val ok = com.rahalgo.driver.trip.FloatingNav.enter(this@MainActivity)
            android.util.Log.i("RahalGo/pip", "رجوعٌ اعتُرض · صُغّرت=$ok")
            if (!ok) {
                // **وجهازٌ لا يدعم النافذةَ لا يُحبَس فيها** — يُترك
                // الرجوعُ لصاحبه.
                isEnabled = false
                onBackPressedDispatcher.onBackPressed()
                isEnabled = true
            }
        }
    }

    /**
     * **يُنادى حين يخرج السائقُ بيده** — زرُّ البيت أو الأخير.
     *
     * **ولا يُنادى عند مكالمةٍ أو إشعارٍ يسحب الشاشة** — وهذا الفارقُ
     * هو سببُ اختياره على `onPause`: **نافذةٌ طافيةٌ تظهر عند كلّ
     * إشعارٍ إزعاجٌ لا خدمة.**
     */
    override fun onUserLeaveHint() {
        super.onUserLeaveHint()
        // **ولا نافذةَ لخريطةٍ ساكنة** — الملاحةُ وحدَها تستحقّها.
        if (!floating.navigating) return
        if (isInPictureInPictureMode) return
        com.rahalgo.driver.trip.FloatingNav.enter(this)
    }

    /** **ويُفعَّل اعتراضُ الرجوع مع الملاحة وحدَها.** */
    fun onNavigatingChanged(on: Boolean) {
        floating.navigating = on
        refreshBackGuard()
    }

    /**
     * **وشاشةُ الرحلة وحدَها يُعترض فيها الرجوع.**
     *
     * (طلبُ المالك ٢٠٢٦-٠٨-٢٤: «زرّ الرجوع يعمل فقط بالخريطة، المفروض
     *  وليس بكلّ البرنامج».)
     *
     * **ومن اعترضه في كلّ شاشةٍ حبس صاحبَه**: يضغط الرجوعَ في «حسابي»
     * فتُصغَّر الخريطةُ بدل أن يرجع، **فلا يعرف كيف يخرج.**
     */
    private fun refreshBackGuard() {
        backToFloating.isEnabled = floating.navigating && onTripScreen
    }

    /** **أهو على شاشة الرحلة الآن؟** — تكتبها الشاشةُ نفسُها. */
    var onTripScreen: Boolean = false
        set(value) {
            field = value
            refreshBackGuard()
        }

    override fun onPictureInPictureModeChanged(
        isInPictureInPictureMode: Boolean,
        newConfig: android.content.res.Configuration,
    ) {
        super.onPictureInPictureModeChanged(isInPictureInPictureMode, newConfig)
        // **والشاشةُ تقرؤها فتُخفي ما لا يُقرأ في مربّعٍ صغير** —
        // **واللمسُ لا يصل نافذةً طافيةً أصلاً**، فأزرارٌ فيها خدعة.
        floating.inPip = isInPictureInPictureMode
        android.util.Log.i("RahalGo/pip", "نافذةٌ طافية=$isInPictureInPictureMode")
    }

    /**
     * **ويُقاس إعادةُ بناء النشاط.**
     *
     * (بلاغُ المالك ٢٠٢٦-٠٨-٢٤: «وقت أرجع أفوت بعد التصغير تخرب
     *  الدنيا».)
     *
     * **وإعادةُ البناء تهدم التركيبَ فتُغلق جلسةُ الملاحة** —
     * `onDispose`. **والسطرُ يقول: أوقع ذلك أم العلّةُ في مكانٍ آخر.**
     */
    override fun onDestroy() {
        android.util.Log.i("RahalGo/pip", "هُدم النشاط · يُعاد=$isChangingConfigurations")
        super.onDestroy()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        // **قبل `super`** — وهي شرطُ المكتبة: تُركّب على النافذة قبل أن
        // يُنشئ النظامُ محتواها.
        installSplashScreen()
        super.onCreate(savedInstanceState)
        android.util.Log.i("RahalGo/pip", "بُني النشاط · محفوظٌ=${savedInstanceState != null}")
        onBackPressedDispatcher.addCallback(this, backToFloating)
        // **ومراقبُ الشبكة يُسجَّل مرّةً** — انظر `Net`: **مراقبٌ لكلّ
        // شاشةٍ يعني عشرةً يوقظهم النظامُ معاً.**
        com.rahalgo.ui.Net.install(this)
        // **وجالبُ الصور يُسجَّل بيدنا** — انظر `Images`: **R8 يحذف ما
        // يُكتشَف بـ`ServiceLoader`**، فتفشل كلُّ صورةٍ بعيدةٍ في نسخة
        // الإصدار وحدَها.
        com.rahalgo.ui.Images.install(this)
        // **وتقاريرُ الانهيار تبدأ قبل أوّل شاشة** — والسقوطُ في الإقلاع
        // أكثرُ ما يقع، **ومن بدأ التقاريرَ بعده لا يراه.**
        Crash.start(debug = BuildConfig.DEBUG)
        // ══════════════════════════════════════════════════════════════
        // **والنواةُ تُركَّب قبل أوّل شاشة**
        // ══════════════════════════════════════════════════════════════
        //
        // **وأندرويدُ يصنع `AuthViewModel` لا نحن** — فلا تُمرَّر إليه
        // النواةُ وسيطاً، **يقرؤها من المُسجَّل.** ومن رسم شاشةً قبل
        // التركيب سقط تطبيقُه في أوّل إطار.
        //
        // **وقع اليومَ (٢٠٢٦-٠٨-١٤)** في أوّل بناءٍ بعد الرفع، **وكشفه
        // الحارسُ باسمه** لا برسالةٍ مبهمة.
        Backend.of(this)
        // ══════════════════════════════════════════════════════════════
        // **ووجهةُ الإشعار تُقرأ قبل أوّل شاشة** (`DLINK`، ٢٠٢٦-٠٩-٢٧)
        // ══════════════════════════════════════════════════════════════
        //
        // **وكان المقصدُ يحمل وجهةَ الطلب/الحديث ولا أحدَ يقرؤها** — فينقر
        // السائقُ إشعاراً فيُفتَح البيتُ لا وجهتُه. **فتُقرأ هنا مرّةً**
        // (`Opened`) **ويستهلكها الغلافُ** — تبويبُ الطلبات أو شاشةُ
        // الدردشات. **وتُستهلَك مرّةً**: من أدار جهازَه لا يُساق إليها ثانية.
        // (مرآةُ الزبون والمتجر.)
        com.rahalgo.ui.Opened.from(intent)
        // ══════════════════════════════════════════════════════════════
        // **وشريطُ النظام يبقى** — الساعةُ والشبكةُ والبطّاريّة
        // ══════════════════════════════════════════════════════════════
        //
        // **جُرّب مدُّ النافذة تحته فرُفض** (المالك ٢٠٢٦-٠٨-١٢: «أنت شلت
        // الشريط الخاصّ بالبطارية وهذا غلط، ما هيك طلبي أبدا»).
        //
        // **والذي كان يُطلب رفعُه شريطٌ آخرُ تحته** — فراغٌ أبيضُ من
        // صنعنا لا من صنع النظام.
        //
        // **وأيقوناتُ النظام داكنة** — أرضُ شريطه فاتحة، **وأيقونةٌ
        // بيضاءُ عليها تختفي.**
        WindowCompat.getInsetsController(window, window.decorView)
            .isAppearanceLightStatusBars = true
        setContent { DriverApp() }
    }

    /**
     * **وإشعارٌ يُنقر والتطبيقُ مفتوح** — `onNewIntent` لا `onCreate`:
     * **بلا هذا يبقى مقصدُ الأمس فيُقرأ وجهةُ أمس** (مرآةُ الزبون والمتجر).
     */
    override fun onNewIntent(intent: android.content.Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        com.rahalgo.ui.Opened.from(intent)
    }

}

@Composable
private fun DriverApp() {
    val context = LocalContext.current

    // **والإطارُ من الوحدة** — السمةُ وشريطا النظام: **قِيس أنّها
    // متطابقةٌ في الثلاثة** (٢٠٢٦-٠٨-١٤).
    // **ولا أذونَ قبل الدخول** (بلاغُ تجربة المالك ٢٠٢٦-١١-١٢): كان يُسأل
    // الموقعَ والإشعارات فوق شاشة الدخول. **وشاشةُ «تجهيز حسابك» بعد الدخول
    // تطلبها كلَّها بسياقها** (الموقع ثمّ الخلفيّة ثمّ الإشعارات) — فالسؤالُ
    // المبكّر مكرَّرٌ ويُحرق رفضاً بلا سياق.
    AppFrame(permissions = emptyList()) { theme, dark ->
        Box(
            Modifier
                .fillMaxSize()
                // **وأرضٌ صريحةٌ تحت الاثنتين** — فلا ومضةٌ بيضاءُ ولا
                // سوداءُ في لحظة التبديل.
                .background(Rahal.colors.canvas)
        ) {
            Destination(theme)

            // **والافتتاحُ صار في `AppFrame`** — انظره: نسخةٌ واحدةٌ
            // للتطبيقات الثلاثة (ملاحظةُ المالك ٢٠٢٦-٠٨-١٩).
        }
    }
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **الوجهة — تُقرَّر هنا لا في شاشة الافتتاح**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (شرط المالك: «يجب ألّا تقرّر Splash بنفسها أين يذهب المستخدم».)
 *
 * **وثلاث حالات**: يُفحص التوكن المحفوظ · فإن صحّ فلوحته · وإلّا فالدخول.
 *
 * **وشاشة انتظار أثناء الفحص لا شاشة دخول**: من له جلسة حيّة **لا يُرى
 * شاشة دخول لحظة** ثمّ تُبدَّل — وهو وميض يُقرأ عطبا.
 */
@Composable
private fun Destination(theme: ThemeState) {
    val vm: AuthViewModel = viewModel()

    // ══════════════════════════════════════════════════════════════════
    // **والبوّابةُ من الوحدة لا نسخةٌ هنا**
    // ══════════════════════════════════════════════════════════════════
    //
    // **كانت هذه الدالّةُ تبني شجرةَ الدخول بنفسها** — استعادةٌ ودخولٌ
    // وانقطاعٌ واسترجاعُ كلمةِ مرور، **ستّون سطراً تكرّر `AuthGate`**
    // (قِيس ٢٠٢٦-٠٨-٢٦).
    //
    // **وكلُّ إصلاحٍ في `AuthGate` كان لا يصل السائق**: خلفيّةُ الثيم
    // الغامق، **وبوّابةُ التحديث**، وما يأتي بعدهما.
    //
    // **وحالةُ الانقطاعِ انتقلت في الاتّجاه المعاكس** — كانت هنا وحدَها،
    // **فأُخذت إلى `AuthGate` فنالتها الثلاثةُ الأخرى.**
    //
    // **ولا إنشاءَ حسابٍ للسائق** (`signup = false` افتراضاً): حسابُه
    // يفتحه المكتب.
    AuthGate(
        vm = vm,
        onSignedIn = { SignedIn(theme, onLogout = vm::logout) },
        // **وتحديثُ السائق توزيعٌ مباشرٌ لا Google Play** (٢٠٢٦-٠٩-٢٧): حزمةُ
        // السائق `ChannelDirect` في سجلّ الإصدار (`release/catalog.go`)، فلا
        // تُعرَض له صفحةُ متجرٍ لا وجودَ لها — بل تنزيلٌ مباشرٌ من موقع رحّال غو،
        // ونصٌّ لدوره. (كان يرث الافتراضَ `showPlay=true` ورابطَ `/app` العامّ.)
        updateShowPlay = false,
        updateFallbackUrl = "https://rahalgo.com/download/driver",
        updateSelfKey = "driver",
        updateBody = stringResource(R.string.update_body_driver),
    )
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **ما بعد الدخول — تبويبتان لا أكثر**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **ولا تبويب لشاشة لم تُبنَ**: زرّ يفتح فراغا يُقرأ عطبا، **ومن ملأ
 * الشريط بأسماء قادمة** جعل نصفه لا يعمل. **يُضاف التبويب مع شاشته.**
 *
 * # والحال يُعاد قراءته عند كلّ عودة
 *
 * **السائق يخرج من التطبيق ويعود بعد ربع ساعة** — وطلب عُرض عليه قد
 * أُخذ، وورديّته قد أُغلقت من المكتب. **وشاشة تعرض ما كان** أسوأ من
 * شاشة تُحمّل.
 */
@Composable
private fun SignedIn(theme: ThemeState, onLogout: () -> Unit) {
    val dark = theme.isDark()
    var tab by rememberSaveable { mutableStateOf(0) }
    // ══════════════════════════════════════════════════════════════════
    // **وما يغطّي التبويبات رايةٌ واحدة**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «افعله الآن بشكلٍ مركزيّ».)
    //
    // **كانت أربعَ راياتٍ تُطفأ في سبعة مواضع** — فنُسيت ثلاثَ مرّات،
    // **فيُضغط الشريطُ ولا يستجيب.** انظر `nav/Overlay.kt`.
    // **ومعجمُ الأقسام يُعطى للوحدة** — هي لا تعرف أقسامَ السائق،
    // **وبندٌ محفوظٌ حُذف من إصدارٍ لاحقٍ يُردّ إلى التبويبات.**
    // **ومعجمُ التطبيق يُعطى للوحدة** — بنودُه هو، وبنودُ المنصّة معها.
    val overlay = rememberOverlay { key ->
        knowsKey(MenuItem.entries.map(MenuItem::asDrawerItem), key)
    }
    val home: HomeViewModel = viewModel()
    // **والخروجُ ببوّابة** (٢٠٢٦-١٠-٠٢) — لا يخرج وفي يده طلب، وتُنهى ورديّتُه
    // وتقف خدمةُ الموقع قبل الخروج (`HomeViewModel.logout`). **وحذفُ الحساب
    // يخرج بلا بوّابة** — لا حسابَ يُسأل عنه.
    val gatedLogout: () -> Unit = { home.logout(onLogout) }
    val orders: OrdersViewModel = viewModel()
    val accountVm: AccountViewModel = viewModel()
    val ratingVm: RatingViewModel = viewModel()
    val walletVm: WalletViewModel = viewModel()
    val historyVm: HistoryViewModel = viewModel()
    val sectionsVm: SectionsViewModel = viewModel()
    // **وصفحاتُ المنصّة عقلُها من الوحدة** — نداءان لا خمسة، ويبقيان.
    val pagesVm: PagesViewModel = viewModel()
    // **ودردشاتُه من الوحدة** — كلُّ دورٍ يدردش.
    val chatsVm: ChatsViewModel = viewModel()
    // **وهدفُه من الوحدة** — والبابُ يُعطى: `me/incentives`.
    val app = LocalContext.current.applicationContext as android.app.Application
    val goalsVm: IncentivesViewModel = vmOf(
        factory = viewModelFactory {
            initializer { IncentivesViewModel(app) { Backend.of(app).me.incentives() } }
        },
    )
    // **والقائمةُ درجٌ ينزلق** — لا شاشةٌ تغطّي: **من فتحها ليقرأ اسماً
    // يرى ما تحتها فيعرف أنّه لم يغادر.**
    val drawer = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()
    /** **البندُ المفتوحُ من القائمة** — وفارغٌ يعني لا شيء. */
    var picked by rememberSaveable { mutableStateOf<MenuItem?>(null) }
    val context = LocalContext.current

    // ══════════════════════════════════════════════════════════════════
    // **طلب الإذن على مرحلتين — لأنّ النظام يرفض غير ذلك**
    // ══════════════════════════════════════════════════════════════════
    //
    // **أوّلا الموقع الدقيق** أثناء الاستعمال، **ثمّ يُطلب التوسيع إلى
    // «طوال الوقت»** من الإعدادات — وأندرويد ١١ فما فوق **لا يعرض
    // نافذة له أصلا.**
    //
    // **ومن طلبهما معا رُدّ طلبه كلّه** بلا أن يُعرض على صاحبه شيء.
    // ══════════════════════════════════════════════════════════════════
    // **الكاميرا — صورةٌ مصغّرة لا ملفّ كامل**
    // ══════════════════════════════════════════════════════════════════
    //
    // **و`TakePicturePreview` تعيد صورةً صغيرةً في الذاكرة** — لا تحتاج
    // مزوّد ملفّات ولا إذن تخزين، **وهي كلّ ما يلزم لإثبات باب.**
    val camera = rememberLauncherForActivityResult(
        ActivityResultContracts.TakePicturePreview(),
    ) { bitmap ->
        if (bitmap != null) {
            orders.sendProof(Proof.shrink(bitmap), LastPoint.value)
        }
    }

    val askCamera = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { granted -> if (granted) camera.launch(null) }

    val askBackground = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions(),
    ) { home.recheckLocation() }

    // ══════════════════════════════════════════════════════════════════
    // **ونافذةُ الإشعار وحدَها لا تُتبَع بإفصاحِ الخلفيّة** (`DRF-04`)
    // ══════════════════════════════════════════════════════════════════
    //
    // **و`ask` تُتبع كلَّ منحٍ بسؤال «طوال الوقت»** — **فمن سُئل عن
    // الإشعار فمنحه وجد نفسَه في إفصاحِ موقعٍ لم يطلبه.**
    val askNotify = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions(),
    ) { home.recheckLocation() }

    // ══════════════════════════════════════════════════════════════════
    // **والإفصاحُ يسبق نافذةَ النظام — شرطُ غوغل**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «نبدأ بالإغلاق واحدةً تلو الأخرى».)
    //
    // **غوغل تشترط إفصاحاً ظاهراً داخل التطبيق قبل طلب الموقع في
    // الخلفيّة** — لا سطراً في سياسة الخصوصيّة: **يُعرض وحدَه، ويُقبل
    // بفعلٍ صريح، ويسبق نافذةَ النظام.** **والتطبيقُ الذي يطلبه بلا
    // إفصاحٍ يُرفض في المراجعة**، وهو أكثرُ ما تُرَدّ به تطبيقاتُ
    // التوصيل.
    //
    // **ولا يُحفظ قبولُه** — يُعرض كلَّما طُلب الإذن: **ومن رفض مرّةً ثمّ
    // عاد يريد الطلبات يقرأ ما يوافق عليه من جديد.**
    var disclose by rememberSaveable { mutableStateOf(false) }
    if (disclose) {
        LocationDisclosure(
            onAgree = {
                disclose = false
                askBackground.launch(LocationPermission.BACKGROUND)
            },
            onDismiss = { disclose = false },
        )
    }

    // ══════════════════════════════════════════════════════════════════
    // **ورقةُ عدّاد الدرّاجة — فوق كلّ تبويب** (قرارُ المالك ٢٠٢٦-١١-٠٥)
    // ══════════════════════════════════════════════════════════════════
    //
    // **تُفتح من مفتاح الدوام ومن الخروج في القائمة** — والخروجُ قد يُطلب من أيّ تبويب،
    // **فتُرسم هنا لا في «لوحتي» وحدَها.**
    home.state.odometer?.let { ask ->
        com.rahalgo.driver.home.OdometerSheet(
            ask = ask,
            actions = com.rahalgo.driver.home.OdometerActions(
                submit = home::submitOdometer,
                skip = home::skipOdometer,
                dismiss = home::dismissOdometer,
                fix = home::fixOdometer,
                cameraDenied = home::odometerCameraDenied,
                bikeAsk = home::askBikeChange,
                bikeConfirm = home::confirmBikeChange,
                bikeCancel = home::cancelBikeChange,
            ),
        )
    }

    // **ونافذةُ طلب سكّر الدوام — فوق كلّ تبويب أيضاً** (قرارُ المالك ٢٠٢٦-١٢-٠١): الخروجُ من القائمة
    // يفتحها من أيّ مكان، **ولا يخرج والدوامُ مقفول.**
    home.state.shiftLock?.let { lock ->
        com.rahalgo.driver.home.ShiftLockDialog(
            ask = lock,
            actions = com.rahalgo.driver.home.ShiftLockActions(
                send = home::sendShiftCloseRequest,
                cancelRequest = home::cancelShiftCloseRequest,
                dismiss = home::dismissShiftLock,
            ),
        )
    }

    val ask = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions(),
    ) { granted ->
        home.recheckLocation()
        // **ثمّ يُطلب «طوال الوقت» كإذن** — فيعرض النظام صفحته وفيها
        // الخيار ظاهرا. **وبلاه يسكت الموقع بمجرّد أن تُطفأ الشاشة**،
        // فيبدو للمكتب واقفا وهو يسير.
        if (granted.values.any { it } && !LocationPermission.backgroundGranted(context)) {
            disclose = true
        }
    }

    // **ويُعاد الفحص عند كلّ عودة إلى الشاشة** — قد يكون غيّره من
    // الإعدادات، **فلا تبقى البطاقة تطلب ما أُعطي.**
    LifecycleResumeEffect(Unit) {
        home.recheckLocation()
        // **وما فاته في الخلفية يُقرأ عند العودة** — أو عند فتحه من إشعار عرض
        // (فحصُ دورة السائق ٢٠٢٦-١٠-٠٢: «لا تحديثَ عند العودة ولا عند نقر الإشعار»).
        orders.onForeground()
        // **ورنّةُ العرض تسكت حين يُفتح التطبيق** — البطاقةُ أمامه (`push/OfferAlert.kt`).
        com.rahalgo.driver.push.OfferAlert.cancelAll(context)
        onPauseOrDispose { }
    }

    // ══════════════════════════════════════════════════════════════════
    // **وتبويب الرحلة يظهر حين تكون ثمّة رحلة**
    // ══════════════════════════════════════════════════════════════════
    //
    // (قرار المالك ٢٠٢٦-٠٨-١٢: «قسم الرحلة يجب أن يكون مخفيّا أساسا،
    //  يظهر فقط عند بدء الرحلة».)
    //
    // **وتبويب فارغ ثلثَ اليوم يُقرأ عطبا** — يفتحه صاحبه فيجد «لا رحلة
    // الآن»، **ثمّ يكفّ عن فتحه** فلا يراه يوم تكون فيه رحلة.
    val hasTrip = orders.state.mine.isNotEmpty()
    // **ومن انتهت رحلته يُعاد إلى الطلبات** — لا يبقى في تبويب اختفى.
    //
    // **ولا شأنَ للورديّة بالشريط بعد اليوم** — «الطلبات» دائمةٌ تشرح
    // الانصراف، **فماتت الحاجةُ إلى قراءتها هنا.**
    LaunchedEffect(hasTrip) {
        // ══════════════════════════════════════════════════════════════
        // **وانتهاءُ الطلب يُغلق الملاحة — لا مغادرةُ الشاشة**
        // ══════════════════════════════════════════════════════════════
        //
        // (بلاغُ المالك ٢٠٢٦-٠٨-٢٤: «المفروض الرحلة تبقى مستمرّة مهما
        //  حصل وأينما ذهب».)
        //
        // **ولا طلبَ يعني لا رحلة** — سُلّم أو أُلغي. **ومحرّكُ موقعٍ
        // يعمل بلا طلبٍ يستنزف بطّاريّةً في جيبِ واقف.**
        if (!hasTrip) orders.closeNav()
        if (!hasTrip && tab == 0) tab = 1
    }

    // ══════════════════════════════════════════════════════════════════
    // **وطلبٌ خرج من يده يُقال لماذا — لا قفزةٌ صامتة** (٢٠٢٦-١٠-٠٢)
    // ══════════════════════════════════════════════════════════════════
    //
    // **كان يُعاد إلى «الطلبات» بلا كلمة** حين يُلغى طلبُه أو يُعاد إلى الطابور
    // — فيظنّ عطباً في هاتفه. **والسببُ من سجلّ الطلب** (`Departures`).
    orders.lostTrip?.let { lost ->
        com.rahalgo.ui.RahalDialog(
            onDismissRequest = orders::dismissLost,
            title = { Text(stringResource(R.string.lost_title, lost.number.toInt())) },
            text = {
                Text(
                    com.rahalgo.driver.orders.Departures.reasonRes(lost.reason)
                        ?.let { stringResource(it) } ?: lost.message,
                )
            },
            confirmButton = {
                DialogConfirmButton(onClick = orders::dismissLost) {
                    Text(stringResource(R.string.lost_ok))
                }
            },
        )
    }

    // **ومن قبِل طلبا فُتحت رحلته** — (قرار المالك ٢٠٢٦-٠٨-١٢).
    LaunchedEffect(orders.startTrip) {
        if (orders.startTrip) {
            tab = 0
            orders.tripOpened()
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **ونقرةُ الإشعار تفتح وجهتَها** (`DLINK`، ٢٠٢٦-٠٩-٢٧)
    // ══════════════════════════════════════════════════════════════════
    //
    // **يقرأ الوجهةَ التي وضعها المقصدُ** (`Opened`) **ويستهلكها مرّةً**
    // (`take`) فلا يُعاد فتحُها عند دوران الجهاز. **ووجهةُ الطلب تفتح تبويبَ
    // الطلبات، ووجهةُ الحديث تفتح شاشةَ الدردشات** — كلاهما الشاشةُ الصحيحةُ
    // لنوع الوجهة، مرآةً للزبون والمتجر.
    //
    // **ولا يُفتَح طلبٌ بعينه ولا حديثٌ بعينه**: الشريطُ لا يقبل تركيزاً على
    // بطاقةِ طلبٍ مفردة، وشاشةُ الدردشات لا تقبل معرّفاً مبدئيّاً —
    // **وذاك تغييرُ ملاحةٍ أوسعُ لم يُطلب.** **والوجهةُ المجهولةُ (عرضٌ مثلاً)
    // تُترَك بلا أثرٍ ضارّ.**
    val waiting = com.rahalgo.ui.Opened.pending
    LaunchedEffect(waiting) {
        when (waiting.type) {
            com.rahalgo.ui.Engagement.DEST_ORDER -> {
                com.rahalgo.ui.Opened.take()
                overlay.clear()
                tab = 1
            }
            com.rahalgo.ui.Engagement.DEST_ORDER_CHAT -> {
                com.rahalgo.ui.Opened.take()
                overlay.show(Overlay.Menu(MenuItem.Chats.name))
            }
            else -> Unit
        }
    }

    // ══════════════════════════════════════════════════════════════════
    // **والرجوعُ من القائمة يغلقها — لا يُخرج من التطبيق**
    // ══════════════════════════════════════════════════════════════════
    //
    // **كُشف بالقياس (٢٠٢٦-٠٨-١٤)**: تُفتح القائمةُ ويُضغط الرجوع
    // **فيقف السائقُ على شاشة الهاتف الرئيسة** — لا على طلباته.
    //
    // **و`ModalNavigationDrawer` لا تلتقطه**: التقاطُها للرجوع ليس
    // مضموناً في كلّ إصدار، **والحارسُ الذي في الأسفل (`overlay.clear`)
    // لا يُركَّب إلّا وشاشةٌ تغطّي** — والقائمةُ ليست منها.
    BackHandler(enabled = drawer.isOpen) { scope.launch { drawer.close() } }

    ModalNavigationDrawer(
        drawerState = drawer,
        // **ولا تُسحب من الحافّة في الرحلة** — **ومن أمال يدَه على
        // المقود سحبها بلا أن يقصد.**
        // **وكانت `tab != 0`** — تُعطَّل في تبويب الرحلة وحدَه.
        // **وملتقطُ النقطة خريطةٌ أيضاً** (حسابي ← عنوان)، **وهو في
        // تبويبٍ آخر.** فمن أزاح الدبّوسَ هناك فتح الدرج.
        //
        // (بلاغُ المالك ٢٠٢٦-٠٩-٠١ — والتعطيلُ عامٌّ في الأربعة.)
        // ══════════════════════════════════════════════════════════════
        // **وتُفتَح بالسحب — إلّا وخريطةٌ تفاعليّةٌ حاضرة** (`DWR`، ٢٠٢٦-٠٩-١٤)
        // ══════════════════════════════════════════════════════════════
        //
        // **وكانت مُعطَّلةً عامّاً** بعد بلاغ المالك ٢٠٢٦-٠٩-٠١ («عند سحب
        // الخريطة تُفتح القائمةُ الجانبيّة») — **وسببُ التعميم مكتوبٌ
        // ومحقّ**: «شرطٌ يُكتب لكلّ شاشةٍ يُنسى في الشاشة الخامسة».
        //
        // **فصار الشرطُ واحداً في الوحدة المشتركة** (`DrawerGesturePolicy`)
        // **وتُعلنه الخريطةُ نفسُها** (`MapGestureLock` في `MapCanvas`
        // و`PickPoint`) — **فمن أضاف شاشةً سادسةً بخريطةٍ نال القفلَ بلا
        // أن يكتب سطراً.**
        //
        // **والدرجُ المفتوحُ يبقى قابلاً للإغلاق بالسحب** — **فلا يُحبَس
        // أحدٌ بدرجٍ لا يُغلَق**، **والخريطةُ خلفَ حاجبٍ حينها فلا تنازع.**
        gesturesEnabled = DrawerGestures.enabledFor(drawer),
        drawerContent = {
            // ══════════════════════════════════════════════════════════
            // **والدرجُ رفيعٌ لا عريض**
            // ══════════════════════════════════════════════════════════
            //
            // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «وأنت مسوّيها عريضةً جدّاً،
            //  خلّيها رفيعةً أفضل».)
            //
            // **وعرضُ `ModalDrawerSheet` الافتراضيُّ ٣٦٠** — وهو نحوُ
            // ثلاثةِ أرباع شاشةِ الجهاز، **فيُغطّي ما تحته فيبدو
            // شاشةً لا درجا.**
            //
            // **ودرجٌ يُرى ما خلفه يقول «أنت لم تغادر»** — فيُغلق
            // بلمسةٍ على ما ظهر منه.
            //
            // **ومئتان بأمر المالك** — (٢٠٢٦-٠٨-١٣: «خلّيه ٢٠٠ أفضل
            // برأيي، جرّبه»).
            //
            // **ويبقى للنصّ مئةٌ وثمانيةٌ وعشرون** بعد الحشوة
            // والأيقونة، **وأطولُ الأسماء نحوُ مئةٍ وعشرين** — فيقع
            // بالكاد. **والحشوةُ ضُيّقت إلى أربعةَ عشرَ** ليبقى فرجٌ:
            // اسمٌ يلامس الحافّة يُقرأ مقصوصاً وإن لم يُقصّ.
            com.rahalgo.ui.AppDrawerSheet {
                MenuDrawer(
                    profile = com.rahalgo.ui.drawerProfile(accountVm, com.rahalgo.ui.R.string.drawer_role_driver),
                    onPick = { key ->
                        overlay.show(Overlay.Menu(key))
                        scope.launch { drawer.close() }
                    },
                    onLogout = gatedLogout,
                    // **ومبدّلُ السمة هنا** — (قرارُ المالك
                    // ٢٠٢٦-٠٨-١٥: «نخلّيها بالقائمة الجانبيّة»).
                    dark = dark,
                    onTheme = { theme.toggle(dark) },
                )
            }
        },
    ) {
    // ══════════════════════════════════════════════════════════════════
    // **والنافذةُ الطافيةُ تُقرأ من النشاط**
    // ══════════════════════════════════════════════════════════════════
    //
    // (بلاغُ المالك ٢٠٢٦-٠٨-٢٤: «بس الخريطة تطلع».)
    //
    // **والشريطان يعيشان هنا لا في شاشة الرحلة** — **فطيُّهما هناك لا
    // يطويهما**، وهو ما ظهر في صورته: خريطةٌ مطموسةٌ بين شريطين.
    val pipHost = androidx.compose.ui.platform.LocalContext.current.let { c0 ->
        remember(c0) {
            var c: android.content.Context? = c0
            while (c is android.content.ContextWrapper && c !is MainActivity) c = c.baseContext
            c as? MainActivity
        }
    }
    val pip = pipHost?.floating?.inPip == true

    // ══════════════════════════════════════════════════════════════════
    // **إعدادُ أوّلِ دخول — طبقةٌ رقيقةٌ فوق الجاهزيّة** (C، ٢٠٢٦-٠٩-٢٧)
    // ══════════════════════════════════════════════════════════════════
    //
    // **يُعرض ما دام لم يكتمل مرّةً** (علمٌ مخزَّنٌ لكلّ جهاز) — فإذا اكتمل
    // لم يظهر ثانيةً، **وإن فسد الإذنُ لاحقاً تولّته `LocationCard`
    // التفاعليّة** لا هذا المعالج. **ولا يُمسح العلمُ بالخروج** — فالإعدادُ
    // فعلٌ على الجهاز لا على الحساب. **ولا منطقَ أذونٍ هنا**: المُطلِقاتُ
    // نفسُها (`ask`/`disclose`/`askNotify`) و`Readiness` مصدرُ الحقيقة.
    val setupPrefs = remember {
        context.getSharedPreferences("driver_setup", android.content.Context.MODE_PRIVATE)
    }
    var setupDone by rememberSaveable {
        mutableStateOf(setupPrefs.getBoolean("complete", false))
    }
    // **واستثناءُ البطّاريّة يُعاد قراءتُه عند كلّ عودة** (بلاغُ المالك ٢٠٢٦-١٠-٠٢:
    // «في مشكلة العمل في الخلفية دون إيقاف»). **كان يُقرأ مرّةً عند الرسم** — فمن
    // سمح في الإعدادات ورجع بقي البندُ غيرَ مؤشَّرٍ وزرُّه ظاهراً كأنّه لم يسمح.
    var batteryExempt by remember { mutableStateOf(com.rahalgo.ui.BatteryGuard.exempt(context)) }
    androidx.lifecycle.compose.LifecycleResumeEffect(Unit) {
        batteryExempt = com.rahalgo.ui.BatteryGuard.exempt(context)
        onPauseOrDispose { }
    }
    if (!setupDone) {
        com.rahalgo.driver.setup.SetupWizard(
            readiness = home.state.readiness,
            batteryExempt = batteryExempt,
            onGrantLocation = { ask.launch(LocationPermission.FIRST_STEP) },
            onEnableGps = { com.rahalgo.driver.location.Readiness.openLocationSettings(context) },
            onGrantBackground = { disclose = true },
            onGrantBattery = { com.rahalgo.ui.BatteryGuard.ask(context) },
            onGrantNotifications = {
                if (LocationPermission.NOTIFICATIONS.isEmpty()) {
                    LocationPermission.openSettings(context)
                } else {
                    askNotify.launch(LocationPermission.NOTIFICATIONS)
                }
            },
            onOpenAppSettings = { LocationPermission.openSettings(context) },
            onStartMapPrep = {
                com.rahalgo.driver.trip.MapPackageWorker.enqueue(
                    context,
                    trigger = com.rahalgo.driver.trip.MapPackageWorker.Companion.Trigger.AUTOMATIC,
                )
            },
            onDone = {
                setupPrefs.edit().putBoolean("complete", true).apply()
                setupDone = true
            },
        )
    } else {

    Scaffold(
        // ══════════════════════════════════════════════════════════════
        // **ولا شريطَ علويًّا في الرحلة**
        // ══════════════════════════════════════════════════════════════
        //
        // (قرار المالك ٢٠٢٦-٠٨-١٢: «التوب بار كمان ألغه بالرحلة، ما
        //  يلزمه».)
        //
        // **ومن يقود لا يقرأ رصيده ولا تقييمه** — والخريطةُ تريد الشاشةَ
        // كلَّها. **وهي موجودةٌ في تبويبين آخرين** يفتحهما حين يقف.
        topBar = {
            // **ولا شريطَ في النافذة الطافية** — انظر `bottomBar`.
            if (tab != 0 && !pip) TopBar(
                balance = home.state.me?.balance ?: 0,
                rating = home.state.me?.rating ?: 0.0,
                ratingCount = home.state.me?.ratingCount ?: 0,
                unread = home.unread,
                // **ورقاقةُ المحفظة تفتح المحفظة** — (قرارُ المالك
                // ٢٠٢٦-٠٨-١٣: «نبني المحفظة بنفس الويب»). **وكانت
                // تنقله إلى اللوحة** حيث سطرُ رصيدٍ لا كشفُ حساب.
                onWallet = { overlay.show(Overlay.Wallet) },
                showBalance = overlay.current != Overlay.Wallet,
                // **ولا كلمةَ فوق الرقم** (قرارُ المالك ٢٠٢٦-١١-١٢: «واضحة انها محفظة واهذا رصيد») — كالزبون.
                // ══════════════════════════════════════════════════════════
                // **والجرسُ يفتح ويُغلق بلمسته هو**
                // ══════════════════════════════════════════════════════
                //
                // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «لازم أوّل لمسةٍ للجرس يفتح
                //  الإشعارات، وإذا لمسناه مرّةً ثانية يسكّر الإشعارات —
                //  ما في داعٍ لزرّ الرجوع».)
                //
                // **والإبهامُ على الجرس أصلاً** حين يريد إغلاقَه —
                // **وطلبُ رحلةٍ إلى زرٍّ آخرَ لإلغاء ما فتحه هنا**
                // حركةٌ زائدة.
                onNotifications = {
                    overlay.toggle(Overlay.Inbox)
                    if (overlay.current == Overlay.Inbox) home.openInbox()
                },
                // **والسمةُ تُقلب من الشريط** — (أمرُ المالك ٢٠٢٦-٠٨-١٣).
                //
                // **واللمسةُ تقلب المرئيَّ لا الحال**: من كان على «اتبع
                // النظام» ونظامُه غامقٌ فلمس **أراد الفاتحة** — لا أن
                // يقفز إلى الغامقة التي هو فيها.
                // **ولا قائمةَ فوق الرحلة** — (قرارُ المالك ٢٠٢٦-٠٨-١٥).
                //
                // **وشاشةُ الرحلة خريطةٌ حيّةٌ وأزرارُ طورٍ يقودها بيدٍ
                // واحدة** — **ودرجٌ يُفتح فوقها يطمسها ثمّ يُغلق**،
                // وبينهما رسمتان كاملتان للخريطة.
                onMenu = if (tab == 0) null else ({ scope.launch { drawer.open() } }),
                onRating = { overlay.show(Overlay.Rating) },
            )
        },
        bottomBar = {
            // ══════════════════════════════════════════════════════════
            // **ولا شريطَ تبويبٍ في النافذة الطافية**
            // ══════════════════════════════════════════════════════════
            //
            // (بلاغُ المالك ٢٠٢٦-٠٨-٢٤ بصورة: «مو مناسب — المفروض بس
            //  الخريطة تطلع ليعرف طريقه».)
            //
            // **ومربّعٌ من بضعة سنتيمترات يتّسع للخريطة وحدَها** —
            // **وشريطُ تبويبٍ فيه يأكل ثلثَه ولا يُضغط**: أندرويد لا
            // يمرّر اللمسَ إلى نافذةٍ طافية.
            if (pip) return@Scaffold
            // ══════════════════════════════════════════════════════════
            // **ويختفي مع بطاقة الرحلة — لتكبر الخريطة**
            // ══════════════════════════════════════════════════════════
            //
            // **(طلبُ المالك ٢٠٢٦-٠٩-٠١:** «وقتَ ننزّله للأسفل يجب أن
            // تختفي معه حتّى أزرارُ الرحلة والطلبات ولوحتي وحسابي،
            // **لتكون شاشةً كبيرةً للخرائط**».)
            //
            // **وشريطُ التبويبات يأخذ عرضَ الشاشة وارتفاعَ إصبع** — ومن
            // طوى بطاقتَه ليرى الطريقَ **وجده باقياً يقضم أسفلَها.**
            //
            // **وفي تبويب الرحلة وحدَه**: هناك خريطةٌ تستحقّ المكان،
            // **وفي «الطلبات» و«لوحتي» لا خريطةَ فلا معنى لإخفائه.**
            //
            // **ويعود بلمسةٍ على مقبض البطاقة** — فلا يُحبَس عن تبويباته.
            if (tab == 0 && !com.rahalgo.driver.trip.TripCollapse.bottom) {
                return@Scaffold
            }
            // ══════════════════════════════════════════════════════════
            // **الرحلة أوّلا — وهي ما يفعله السائق**
            // ══════════════════════════════════════════════════════════
            //
            // (مواصفة المالك ٢٠٢٦-٠٨-١٢: «أوّل قسم يكون الخريطة نسمّيها
            //  الرحلة، والقسم الثاني الطلبات».)
            // **الشريطُ الموحّد** (`RahalNavigationBar`) — كالمتجر والمندوب: أرضٌ بيضاءُ وخطٌّ رفيعٌ ولونُ
            // العلامة للمختار (إعادةُ التصميم ٢٠٢٦-١١-١١).
            com.rahalgo.ui.RahalNavigationBar {
                if (hasTrip) {
                    RahalNavTab(
                        // ══════════════════════════════════════════════
                        // **والتبويبُ يخرج من الحساب — كما في الويب**
                        // ══════════════════════════════════════════════
                        //
                        // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «إذا كنتُ داخل حسابي
                        //  وضغطتُ الشاشة الرئيسيّة يجب أن يذهب إلى
                        //  الشاشة الرئيسيّة أو أيّ قسمٍ آخر… انظر كيف
                        //  هي على الويب، يجب أيضاً أن تكون كذلك على
                        //  التطبيق».)
                        //
                        // **وكان الحسابُ يغطّي فوق التبويبات**، فيضغط
                        // «الرئيسيّة» فيتبدّل التبويبُ تحته **ولا يتغيّر
                        // ما يراه** — فيظنّ الزرَّ معطّلا.
                        //
                        // **وشريطٌ يُضغط ولا يستجيب أسوأُ من شريطٍ
                        // مخفيّ**: المخفيُّ يقول «لا مخرجَ هنا»،
                        // **والصامتُ يقول «معطّل».**
                        selected = tab == 0 && overlay.isClear,
                        onClick = { overlay.clear(); tab = 0; orders.refresh() },
                        icon = R.drawable.ic_trip,
                        label = R.string.nav_trip,
                    )
                }
                // ══════════════════════════════════════════════════════
                // **وتبويبُ الطلبات دائمٌ — ويشرح الانصراف**
                // ══════════════════════════════════════════════════════
                //
                // **كان يختفي بانصرافه** (٢٠٢٦-٠٨-١٣)، فيهبط الشريطُ
                // إلى أيقونةٍ واحدةٍ حين لا رحلةَ معه — **وشريطٌ
                // بأيقونةٍ واحدةٍ يُقرأ عطبا.**
                //
                // **والإخفاءُ كان يُضيّع الجواب**: المنصرفُ يفتح
                // تطبيقَه فلا يرى الطلبات **ولا يعرف لماذا** — وشاشتُها
                // مبنيّةٌ لتشرح ذلك بعينه.
                //
                // **والشريطُ لا يتبدّل تحت إبهامه** مع كلّ ورديّةٍ
                // تُفتح وتُغلق — فيضغط ما لم يقصد.
                RahalNavTab(
                    selected = tab == 1 && overlay.isClear,
                    onClick = { overlay.clear(); tab = 1; orders.refresh() },
                    icon = R.drawable.ic_orders,
                    label = R.string.nav_orders_all,
                )
                // **ولا تبويبَ للسجلّ** — (قرارُ المالك ٢٠٢٦-٠٨-١٣:
                // «احذف أيقونة السجلّ ما ظلّ إلها داعٍ صح، لأنّها صارت
                // بالقائمة»).
                //
                // **وبابان لشاشةٍ واحدةٍ يزاحمان** — والشريطُ السفليُّ
                // لما يُفتح كلَّ دقيقة، **والسجلُّ يُفتح بسؤال.**
                // **ومربّعاتُ لوحةٍ لا بيت** — البيتُ يقول «الرئيسيّة»، وموضعُها ثالث.
                RahalNavTab(
                    selected = tab == 2 && overlay.isClear,
                    onClick = { overlay.clear(); tab = 2; home.refresh() },
                    icon = R.drawable.ic_dashboard,
                    label = R.string.act_my_board,
                )
                // ══════════════════════════════════════════════════════
                // **و«ملفي» تبويبٌ دائمٌ بصورته هو**
                // ══════════════════════════════════════════════════════
                //
                // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «نعم ابدأ بإنزال ملفي
                //  الشخصيّ».)
                //
                // **وأيقونتُه صورتُه لا رسمُ شخصٍ عامّ** — والسببُ
                // كتبه المالكُ حين طلب وضعَها في الشريط العلويّ: «هذا
                // حسابُك أنت، والسائقُ قد يفتح تطبيقاً على هاتف
                // زميله، أو يُسلَّم هاتفُ الشركة لسائق الورديّة
                // التالية». **فلو صارت رسماً عامّاً ضاع ذلك الخبر.**
                //
                // **وهو دائمٌ فيُثبّت الشريط**: كان يهبط إلى أيقونةٍ
                // واحدةٍ حين ينصرف بلا رحلة — **وشريطٌ بأيقونةٍ واحدةٍ
                // يُقرأ عطبا.**
                // **وحسابي أيقونةُ شخصٍ لا صورةَ بروفايل** (قرارُ المالك ٢٠٢٦-٠٨-٢٣: «أيقونةُ حسابي ألغِ
                // اللوغو ووحّدها بشكلٍ مركزيٍّ مع المتجر والزبون والسائق والمندوب»).
                RahalNavTab(
                    selected = overlay.current == Overlay.Account,
                    onClick = { overlay.show(Overlay.Account) },
                    icon = com.rahalgo.ui.R.drawable.ic_user,
                    label = R.string.nav_profile,
                )
            }
        },
    ) { padding ->
        // **والرحلةُ بلا حاشيةٍ عليا** — الخريطةُ تمتدّ تحت شريط النظام،
        // **وما فوقها يدفع نفسَه بنفسه.** وسائرُ الشاشات تُحاذي شريطَها.
        Box(
            Modifier.padding(
                top = if (tab == 0) 0.dp else padding.calculateTopPadding(),
                bottom = padding.calculateBottomPadding(),
            ),
        ) {

            // ══════════════════════════════════════════════════════════
            // **وحسابُه يغطّي التبويبَ ولا يصير تبويبا**
            // ══════════════════════════════════════════════════════════
            //
            // (قرارُ المالك ٢٠٢٦-٠٨-١٣: «بالطبع تفتح صفحةً كاملة».)
            //
            // **وتبويبٌ رابعٌ يزاحم ثلاثةً تُستعمل كلَّ دقيقة** — والحسابُ
            // يُفتح مرّةً في الشهر. **ويُدخَل من صورته حيث يتوقّعه**، لا
            // من شريطٍ سفليٍّ يتعلّمه.
            //
            // **والرجوعُ من زرّ النظام أيضاً** — إبهامٌ يعود بما تعوّد.
            // ══════════════════════════════════════════════════════════
            // **وما يغطّي يُعرض هنا — فرعٌ واحدٌ لا أربعة**
            // ══════════════════════════════════════════════════════════
            //
            // **ورجوعُ النظام يُطفئ ما يغطّي** — لا يخرج من التطبيق.
            // **والسجلُّ مبنيٌّ فعلاً** فيُفتح من القائمة ولا يُبنى
            // مرّتين، **وما لم يُملأ يقول ذلك** ولا يُوهم بعطب.
            val over = overlay.current
            // **ومن غادر الإشعاراتِ بأيّ طريقٍ أغلقها** — تبويباً أو
            // رجوعاً أو قائمة. **وحالٌ تبقى محمّلةً تُعرض قديمةً حين
            // يعود**، فيقرأ خبراً مضى.
            LaunchedEffect(over) {
                if (over != Overlay.Inbox) home.closeInbox()
            }
            if (over != Overlay.None) {
                BackHandler { overlay.clear() }
                when (over) {
                    Overlay.Account -> AccountScreen(
                        vm = accountVm,
                        onLoggedOut = onLogout,
                        // **ولا عناوينَ للسائق** — (قرارُ المالك
                        // ٢٠٢٦-٠٨-١٨): **العنوانُ حاجةُ من يُوصَّل
                        // إليه، والسائقُ يُوصِّل.**
                        showAddresses = false,
                    )
                    Overlay.Rating -> RatingScreen(vm = ratingVm)
                    // **«بطاقاتي» للزبون والمتجر وحدَهما** (٢٠٢٦-١١-٢٧) — ولا يفتحها السائق؛ `when` تُتمّ.
                    Overlay.Cards -> Unit
                    // **وكلُّ صفحةٍ تُفتح من القائمة أو الشريط ترجع بسهم** (مراجعةُ المالك
                    // ٢٠٢٦-١٠-٣٠)، **والإشعاراتُ وحدَها بلا سهم** — بقرارِه.
                    Overlay.Wallet -> WalletScreen(vm = walletVm, neutralCompensation = true, onBack = { overlay.clear() })
                    // **وصندوقُ الإشعارات يُقرأ ثمّ يُغلق** — وفارغٌ
                    // حتّى يصل، **فلا تُعرض قائمةٌ فارغةٌ على أنّها
                    // «لا إشعارات».**
                    Overlay.Inbox -> InboxSheet(
                        items = home.inbox.orEmpty(),
                        onMarkAll = home::markAllRead,
                        onOpen = home::markOneRead,
                        // **وعلى الخريطة لا شريطَ فوقه** — فيدفع نفسَه عن شريط النظام.
                        statusBarInset = tab == 0,
                    )
                    is Overlay.Menu ->
                        // **وبنودُ المنصّة أوّلا** — شاشتُها من الوحدة،
                        // **ولا يعرفها تعدادُ السائق أصلا.**
                        if (PlatformPages.has(over.key)) {
                            PlatformScreen(vm = pagesVm, key = over.key, role = HelpRole.Driver, onBack = { overlay.clear() })
                        } else {
                            when (
                                val item = MenuItem.entries.firstOrNull { it.name == over.key }
                            ) {
                                // **ولا شيءَ لاسمٍ لا يعرفه** — والحارسُ
                                // فوق يمنع وقوعَها، **وهذه لأنّ `when`
                                // يجب أن تُتمّ.**
                                null -> Unit
                                MenuItem.History -> OverlayPage(stringResource(R.string.menu_history), onBack = { overlay.clear() }) {
                                    HistoryScreen(vm = historyVm)
                                }
                                // **والفتحُ يطلب القائمة** (بلاغُ المالك ٢٠٢٦-١٠-٠٣: «يتمّ تحميلُ
                                // الصفحة وتتأخّر… تعذّر التحميل») — **كان لا يُطلَب شيءٌ أصلاً**،
                                // فتدور الدوّارةُ عشرين ثانيةً ثمّ «تعذّر»، وزرُّ الإعادة وحدَه يحمّل.
                                MenuItem.Chats -> {
                                    LaunchedEffect(Unit) { chatsVm.load(force = true) }
                                    OverlayPage(stringResource(com.rahalgo.ui.R.string.menu_chats), onBack = { overlay.clear() }) {
                                        ChatsScreen(chatsVm, titled = false)
                                    }
                                }
                                MenuItem.Rewards -> {
                                    LaunchedEffect(Unit) { goalsVm.load() }
                                    IncentivesScreen(goalsVm, onBack = { overlay.clear() })
                                }
                                MenuItem.AddLandmark -> {
                                    // **ومعالمُه اليوم تُقرأ عند الفتح** (قرارُ المالك ٢٠٢٦-١١-٠٥).
                                    LaunchedEffect(Unit) { orders.loadLandmarkToday() }
                                    OverlayPage(stringResource(R.string.menu_add_landmark), onBack = { overlay.clear() }) {
                                        com.rahalgo.driver.menu.AddLandmarkScreen(
                                            onSend = { name, kind -> orders.suggestLandmark(name, kind) { overlay.clear() } },
                                            sending = orders.landmarkSending,
                                            today = orders.landmarkToday,
                                        )
                                    }
                                }
                                else -> OverlayPage(stringResource(item.label), onBack = { overlay.clear() }) {
                                    MenuScreen(vm = sectionsVm, item = item)
                                }
                            }
                        }
                    Overlay.None -> Unit
                }
                return@Box
            }

            // **«انت عند باب البناية؟»** بعد التسليم (قرارُ المالك ٢٠٢٦-١٠-٢١).
            // **وشكلُها نافذةٌ بأيقونةٍ وسطرٍ واحد** (ملاحظةُ المالك ٢٠٢٦-١١-١٢: «احترافي اكثر والكتابة ختصرها»).
            if (orders.askEntranceFor != null) {
                com.rahalgo.ui.RahalDialog(
                    onDismissRequest = orders::skipEntrance,
                    icon = {
                        androidx.compose.foundation.layout.Box(
                            androidx.compose.ui.Modifier
                                .size(com.rahalgo.design.Rahal.size.touch)
                                .clip(androidx.compose.foundation.shape.CircleShape)
                                .background(com.rahalgo.design.Rahal.colors.brand.copy(alpha = 0.12f)),
                            contentAlignment = androidx.compose.ui.Alignment.Center,
                        ) {
                            androidx.compose.material3.Icon(
                                painter = androidx.compose.ui.res.painterResource(R.drawable.ic_pin),
                                contentDescription = null,
                                tint = com.rahalgo.design.Rahal.colors.brand,
                                modifier = androidx.compose.ui.Modifier.size(com.rahalgo.design.Rahal.icon.md),
                            )
                        }
                    },
                    title = {
                        Text(
                            stringResource(R.string.entrance_title),
                            fontWeight = androidx.compose.ui.text.font.FontWeight.Bold,
                            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                            modifier = androidx.compose.ui.Modifier.fillMaxWidth(),
                        )
                    },
                    text = {
                        Text(
                            stringResource(R.string.entrance_body),
                            color = com.rahalgo.design.Rahal.colors.inkMuted,
                            style = com.rahalgo.design.Rahal.type.body,
                            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                            modifier = androidx.compose.ui.Modifier.fillMaxWidth(),
                        )
                    },
                    confirmButton = {
                        com.rahalgo.ui.RahalButton(
                            onClick = { orders.saveEntrance() },
                            compact = true,
                            modifier = androidx.compose.ui.Modifier.fillMaxWidth(),
                        ) { Text(stringResource(R.string.entrance_yes), style = com.rahalgo.design.Rahal.type.button, maxLines = 1) }
                    },
                    dismissButton = {
                        com.rahalgo.ui.RahalOutlineButton(
                            onClick = { orders.skipEntrance() },
                            compact = true,
                            modifier = androidx.compose.ui.Modifier.fillMaxWidth(),
                        ) { Text(stringResource(R.string.entrance_no), style = com.rahalgo.design.Rahal.type.button, maxLines = 1) }
                    },
                )
            }
            when {
                tab == 0 -> TripScreen(
                    routeSource = orders.routeSource,
                    // **والجلسةُ من نموذج العرض** — فتنجو من التبويب.
                    navSession = orders.navSession,
                    following = orders.following,
                    onFollow = orders::follow,
                    onReplay = { fixes ->
                        if (fixes.isEmpty()) orders.stopReplay() else orders.startReplay(fixes)
                    },
                    onReplayRetarget = orders::retargetReplay,
                    demoTrip = orders.demoTrip,
                    demoLegEnd = orders.demoLegEnd,
                    onArmDemo = orders::armDemo,
                    voice = orders.voice,
                    // **وحالُ الكتم من نموذج العرض** — تراقبه الواجهة
                    // فيتبدّل شكلُ الزرّ في الإطار التالي للضغطة.
                    voiceMuted = orders.voiceMuted,
                    state = orders.trip(LastPoint.value),
                    actions = TripActions(
                        step = orders::step,
                        stopStep = orders::stepStop,
                        handGoods = orders::handGoods,
                        requestLive = orders::requestLive,
                        reportClosure = orders::reportRoadClosure,
                        setDeliveryCode = { orders.deliveryCode = it },
                        setShamcash = { orders.shamcash = it },
                        setCommission = { id, a -> orders.commission = id to a },
                        capture = {
                            // **والإذن يُطلب عند الحاجة لا عند الدخول** —
                            // **كاميرا تُطلب في أوّل فتحة** تُرفض.
                            if (ContextCompat.checkSelfPermission(
                                    context,
                                    android.Manifest.permission.CAMERA,
                                ) == android.content.pm.PackageManager.PERMISSION_GRANTED
                            ) {
                                camera.launch(null)
                            } else {
                                askCamera.launch(android.Manifest.permission.CAMERA)
                            }
                        },
                        chat = {
                            if (orders.chat != null) orders.closeChat() else orders.openChat()
                        },
                        askAgree = orders::askAgree,
                        askEdit = orders::askEdit,
                        agree = orders::agree,
                        askPriceEdit = orders::askPriceEdit,
                        priceEdit = orders::priceEdit,
                        dismissPriceEdit = orders::dismissPriceEdit,
                        askEditRequest = orders::askEditRequest,
                        sendEditRequest = orders::sendEditRequest,
                        dismissEditRequest = orders::dismissEditRequest,
                        askFeeRequest = orders::askFeeRequest,
                        requestSplit = orders::requestSplit,
                        undoSplit = orders::undoSplit,
                        sendFeeRequest = orders::sendFeeRequest,
                        dismissFeeRequest = orders::dismissFeeRequest,
                        withdrawEditRequest = orders::withdrawEditRequest,
                        fetchAmount = orders::fetchAmount,
                        dismissAgree = orders::dismissAgree,
                        pickStop = orders::open,
                        takeOffer = orders::accept,
                        dismissOffer = orders::dismissOffer,
                        askFail = orders::askFail,
                        fail = orders::fail,
                        dismissFail = orders::dismissFail,
                        retryProblem = orders::askFail,
                        problem = { orders.reportProblem(it, LastPoint.value) },
                        emergency = { orders.emergency(LastPoint.value) },
                        retryEmergency = orders::retryEmergency,
                        dismissEmergency = orders::dismissEmergency,
                        toggleVoice = orders::toggleVoice,
                        // **«افتح في خرائط غوغل»** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — تعمل بخرائطها المحفوظة بلا إنترنت.
                        openMaps = { openMaps(context, orders.trip(LastPoint.value)) },
                        toOrders = { tab = 1 },
                        // ══════════════════════════════════════════════
                        // **اختيارُ المسار** — إغلاقُ واجهة ٧
                        // ══════════════════════════════════════════════
                        //
                        // **والفحصُ في نموذج العرض** — الشاشةُ تسلّم
                        // ما قُبل ولا تتفاءل (البند ١٨).
                        checkBetterRoute = orders::checkBetterRoute,
                        loadAlternatives = { gen, target, lat, lng, reason, fp, geom ->
                            orders.loadAlternatives(gen, target, lat, lng, reason, fp, geom)
                        },
                        askCorrelation = { routeId, fixes, done ->
                            orders.askCorrelation(routeId, fixes, done)
                        },
                        onRouteInstalled = { gen, target, reason ->
                            orders.onRouteInstalled(gen, target, reason)
                        },
                        previewRoute = { orders.previewRoute(it) },
                        confirmRoute = { gen, target, lat, lng, progress, healthy ->
                            orders.confirmRoute(gen, target, lat, lng, progress, healthy)
                        },
                        onRouteCommitted = { orders.onRouteCommitted() },
                        clearChoices = { orders.clearChoices() },
                    ),
                    chat = orders.chat,
                    chatActions = ChatActions(
                        send = orders::sendMessage,
                        close = orders::closeChat,
                        sendPhoto = orders::sendChatPhoto,
                        sendVoice = orders::sendChatVoice,
                    ),
                    chatUnread = orders.chatUnread,
                )

                tab == 2 -> HomeScreen(
                    state = home.state,
                    actions = HomeActions(
                        toggleShift = home::toggleShift,
                        refresh = home::refresh,
                        // **شروطُ العمل** (قرارُ المالك ٢٠٢٦-١١-٠٥).
                        openTerms = { home.openTerms() },
                        acceptTerms = home::acceptTerms,
                        closeTerms = home::closeTerms,
                        closeSummary = home::closeSummary,
                        dismissRejected = home::dismissRejected,
                        enableLocation = {
                            when {
                                !LocationPermission.granted(context) ->
                                    ask.launch(LocationPermission.FIRST_STEP)

                                // ══════════════════════════════════════
                                // **وخدمةُ النظام مطفأةٌ تُفتَح صفحتُها**
                                // ══════════════════════════════════════
                                //
                                // **ولا تُفتَح «معلوماتُ التطبيق»** —
                                // **فالخطأُ ليس في أذوننا بل في مفتاح
                                // النظام**، **ومن وقع على صفحة التطبيق
                                // بحث فيها عمّا ليس فيها.**
                                !com.rahalgo.driver.location.Readiness
                                    .serviceEnabled(context) ->
                                    com.rahalgo.driver.location.Readiness
                                        .openLocationSettings(context)

                                !LocationPermission.backgroundGranted(context) ->
                                    disclose = true

                                // **وآخر ملجأ الإعدادات** — لمن رفض
                                // نهائيّا فلا يعرض النظام له نافذة بعدها.
                                else -> LocationPermission.openSettings(context)
                            }
                        },
                        // ══════════════════════════════════════════
                        // **وإذنُ الإشعار يُطلب وحدَه** (`DRF-04`)
                        // ══════════════════════════════════════════
                        //
                        // **ولا يُطلب مع الموقع هنا** — **فمن مُنع من
                        // الإعلان عن توفّره لأجل الإشعار يريد الإشعارَ
                        // وحدَه**، **ونافذتان لطلبٍ واحدٍ تُربكان.**
                        //
                        // **وقبل ١٣ لا إذنَ يُطلب** — **فتُفتح صفحةُ
                        // النظام**: هناك تُشغَّل قناةُ الإشعارات.
                        enableNotifications = {
                            if (LocationPermission.NOTIFICATIONS.isEmpty()) {
                                LocationPermission.openSettings(context)
                            } else {
                                askNotify.launch(LocationPermission.NOTIFICATIONS)
                            }
                        },
                        openAppSettings = { LocationPermission.openSettings(context) },
                        logout = gatedLogout,
                    ),
                )

                else -> OrdersScreen(
                    state = orders.state,
                    actions = OrdersActions(
                        accept = orders::accept,
                        startTrip = { id ->
                            orders.open(id)
                            tab = 0
                        },
                        refresh = orders::refresh,
                        decline = orders::declineOffer,
                        openBoard = { overlay.clear(); tab = 2; home.refresh() },
                    ),
                )
            }
        }
    }
    }
    }
}


/**
 * **يسلّم الوجهة لتطبيق الخرائط في الجهاز.**
 *
 * **ولا تُبنى ملاحة داخل تطبيق توصيل** — السائق يعرف تطبيقه ويثق بصوته،
 * **وبناء ملاحة يعني خادم توجيه وصوتا وتحديث خرائط** لا طائل منه.
 *
 * **والوجهة هي وجهة اللحظة**: المتجر قبل الاستلام، والزبون بعده.
 */
private fun openMaps(context: android.content.Context, trip: TripState) {
    val target = if (trip.step >= com.rahalgo.driver.trip.TripStep.PICKED_UP) {
        trip.door ?: trip.dropoff
    } else {
        trip.pickup ?: trip.dropoff
    } ?: return
    val at = "${target.latitude},${target.longitude}"
    // **ملاحةُ غوغل مباشرةً إن وُجدت** — وإلّا أيُّ تطبيق خرائط في الجهاز.
    val google = android.content.Intent(
        android.content.Intent.ACTION_VIEW,
        android.net.Uri.parse("google.navigation:q=$at"),
    ).setPackage("com.google.android.apps.maps")
    val any = android.content.Intent(android.content.Intent.ACTION_VIEW, android.net.Uri.parse("geo:$at?q=$at"))
    // **ولو لم يكن في الجهاز تطبيق خرائط** — لا يسقط التطبيق.
    runCatching { context.startActivity(google) }.onFailure { runCatching { context.startActivity(any) } }
}

/**
 * **صفحةٌ من القائمة برأسٍ بسهم** — كما في المتجر (`OverlayPage` هناك). **والرأسُ فوق
 * الصفحة لا فيها**، فيبقى السهمُ ظاهراً وهي تحمّل.
 */
@Composable
private fun OverlayPage(title: String, onBack: () -> Unit, content: @Composable () -> Unit) {
    Column(Modifier.fillMaxSize()) {
        com.rahalgo.ui.PageHeader(
            title = title,
            onBack = onBack,
            modifier = Modifier.padding(start = Rahal.space.lg, end = Rahal.space.lg, top = Rahal.space.sm),
        )
        Box(
            Modifier
                .fillMaxSize()
                .weight(1f),
        ) { content() }
    }
}
