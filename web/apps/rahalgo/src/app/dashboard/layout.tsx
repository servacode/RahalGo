"use client";

/** لوحة الإدارة — تستخدم الهيكل العائم المشترك (نسخة واحدة مركزية). */

import { useEffect, useMemo, useState } from "react";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { getMessages, defaultLocale } from "@rahalgo/i18n";
import {
  DashboardChrome,
  type ChromeNavItem,
  IconDashboard,
  IconOrder,
  IconWarning,
  IconUsers,
  IconStore,
  IconZones,
  IconRoute,
  IconLocation,
  IconPromos,
  IconCatGifts,
  IconSupport,
  IconSettings,
  IconWallet,
  IconBalance,
  IconHistory,
  IconReports,
  IconMonitor,
  IconMoto,
  IconArrowOut,
  IconTrendUp,
  IconReceipt,
  IconCash,
  IconTarget,
  IconSignup,
  IconHourglass,
  BootScreen,
  IconShieldCheck,
  IconWhatsApp,
  wsBase,
  useLiveData,
} from "@rahalgo/ui";
import { PasswordGate } from "@rahalgo/auth";
import { api, mediaUrl, tokenStore } from "@/lib/api";
import { useAuth, canAccessPanel } from "@/lib/auth";
import { EmergencyBanner } from "@/components/admin/EmergencyBanner";
import { OutageBanner } from "@/components/admin/OutageBanner";

const m = getMessages(defaultLocale);

/**
 * القائمة الجانبية — **خريطةُ ما يملكه من يقف أمامها**، لا قائمة ثابتة.
 *
 * كانت ستّة عشر عنصراً يراها الثلاثة: المالية ترى «المناطق» و«الأكواد
 * الترويجية» و«واتساب» ولا تملك فيها زرّاً واحداً، والعمليات تفتح «الإعدادات»
 * فتجدها للقراءة. **ورؤيةُ بابٍ لا يُفتح أسوأ من عدم رؤيته**: من رآه ظنّ أن
 * له فيه شأناً فأضاع وقته يبحث عن الزرّ.
 *
 * والقاعدة مسجّلة في هذا المشروع نفسه منذ R-34 — طُبّقت على شارة المحفظة
 * ونُسيت هنا. وهذا تطبيقها حيث تنتمي أصلاً.
 */
// ══════════════════════════════════════════════════════════════════════
// **وبابٌ يُفتح بقدرةٍ لا باسم دور** (٢٠٢٦-٠٩-١٢)
// ══════════════════════════════════════════════════════════════════════
//
// **و`roles` باقيةٌ لما لم يُصنَّف بعد** — **و`caps` هي الوجهةُ**:
// **دورٌ جديدٌ يحمل قدرةً يرى بابَها بلا أن يُكتب اسمُه هنا.**
//
// **وذاك `ADG-1` في العرض**: اسمُ الدور حقيقةٌ ثانيةٌ في العميل تفترق
// يوماً — **وقد افترقت في الوجود من قبل.**
type NavItem = ChromeNavItem & { roles?: string[]; caps?: string[] };

const ALL_NAV: NavItem[] = [
  // **الرئيسيّةُ لمدير المنصّة وحدَه** (قرارُ المالك ٢٠٢٦-١٠-٠٤) — فيها المالُ
  // كلُّه، **وبقيّةُ الموظّفين يهبطون على أوّل بابٍ يملكونه** كما كانوا.
  { href: "/dashboard", label: m.terms.dashboard, icon: IconDashboard,
    caps: ["platform.overview"] },
  // التشغيل اليومي — مشتركٌ بين الثلاثة
  { href: "/dashboard/orders", label: m.terms.orders, icon: IconOrder,
    caps: ["orders.read"] },
  // **والسجلُّ بابٌ ثانٍ** — «ماذا جرى؟» سؤالٌ غيرُ «ما الذي يحتاجني الآن؟».
  { href: "/dashboard/history", label: m.admin.nav.history, icon: IconHistory,
    caps: ["orders.read"] },
  // **«طلبات الواتساب»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — طلبٌ وصل على الواتساب يُكتب هنا وينزل
  // للسائقين مباشرةً. **للأدمن والموظفين بقدرته** — ويمنحها الأدمنُ لأيّ دورٍ من «الأدوار».
  { href: "/dashboard/whatsapp", label: m.admin.nav.whatsappOrders, icon: IconWhatsApp,
    caps: ["orders.whatsapp"] },
  // **«رسالة للمتاجر»** (قرارُ المالك ٢٠٢٦-١١-١٨) — واتساب وإشعارُ التطبيق لكلّ المتاجر، بقدرة الإعلان نفسِها.
  { href: "/dashboard/store-message", label: m.admin.nav.storeMessage, icon: IconWhatsApp,
    caps: ["content.manage"] },
  // ══════════════════════════════════════════════════════════════════
  // **والحساباتُ ثالثاً — أهمُّ ما بعد الطلبات اليوم**
  // ══════════════════════════════════════════════════════════════════
  //
  // (قرارُ المالك ٢٠٢٦-٠٨-٠٨: «الحسابات انقلها فوق السوق لأنّها تهمّنا أكثرَ
  //  شيءٍ بعد الطلبات».)
  //
  // **وكان السوقُ هنا بقرارٍ سابقٍ صحيحٍ يومَه** (٢٠٢٦-٠٨-٠٤: «انقل السوق
  // تحت سجلّ الطلبات، لأنّه أكثرُ شيءٍ يهمّنا بعد الطلبات») — **والمنصّةُ
  // يومَها تعمل، واليومَ تُبنى**: تُفتح الحساباتُ كلَّ يومٍ لإنشاء مندوبٍ
  // وسائقٍ ومتجر، **والسوقُ ينتظر أصنافاً لم تُضَف بعد.**
  //
  // **وترتيبُ القائمة يقول ما يهمّ** — ومن وضع بابَه اليوميَّ في آخرها مرّر
  // عينَه على عشرة أبوابٍ ليصل إليه، **ثمّ حفظ موضعَه فصار لا يقرأ القائمة
  // أصلاً.**
  //
  // **وبابٌ واحدٌ لكلّ من في المنصة**: الزبائنُ والمتاجرُ والسائقون
  // والمندوبون تبويباتٌ فيه — بجداولهم كما هي.
  // **وملفُّ المتجر تابعٌ للحسابات** — يُلوّن بندَها (`activeAlso`) فلا يضيع الموظّفُ مكانَه.
  { href: "/dashboard/users", label: m.terms.accounts, icon: IconUsers,
    caps: ["users.read"], activeAlso: ["/dashboard/merchants"] },
  // **والأدوارُ والصلاحيّاتُ في الإعدادات لا هنا** (قرارُ المالك ٢٠٢٦-١٠-٢٥) — تُضبط مرّةً
  // وتُترك، **وبابُها `/dashboard/roles` باقٍ** (موضوعُ «الأدوار والصلاحيات» في الإعدادات).
  // **والسوقُ يليها** — ما يُعرض وما نفد وما ينتظر المراجعة.
  // **وبقدرته لا بقدرة المحتوى** (قرارُ المالك ٢٠٢٦-١٠-٠٥) — موظّفُ العمليّات يرتّبه.
  { href: "/dashboard/sections", label: m.admin.nav.sections, icon: IconStore,
    caps: ["market.manage"] },
  // **الشكاوى والتقييماتُ بابٌ واحد** — جوابان لسؤالٍ واحد: «ما رأيُ الناس
  // بنا؟». ومن رأى سائقاً هبط تقييمُه يقرأ شكاواه في المكان نفسِه.
  // (قرارُ المالك ٢٠٢٦-٠٨-٠٨.)
  // **«المشاكل والتعويضات» — الشكاوى والتقييمات والخسائر والنزاعات وتعويض البضاعة بقسمٍ واحد**
  // (قرارُ المالك ٢٠٢٦-١٠-٢٥). وكلُّ تبويبٍ فيه بقدرته.
  { href: "/dashboard/tickets", label: m.admin.nav.problems, icon: IconSupport,
    caps: ["support.manage", "finance.read", "disputes.manage"],
    // **والروابطُ القديمةُ لتبويباته تلوّنه** — التعويضاتُ والخسائرُ صارت تبويباتٍ فيه.
    activeAlso: ["/dashboard/compensations", "/dashboard/losses"] },
  // **الطارئُ يبقى ظاهراً حتى يُغلقه إنسان** — والوقتُ لا يطمئنّ على أحد.
  { href: "/dashboard/emergencies", label: m.admin.nav.emergencies, icon: IconWarning,
    caps: ["emergencies.manage"] },
  { href: "/dashboard/leads", label: m.terms.leads, icon: IconSignup,
    caps: ["merchants.verify"] },
  // **طلباتُ الفروع** — «أضف فرع» من صاحب المتجر أو المندوب، بقدرة طلبات الانضمام نفسِها، وشارتُها عددُ المنتظر.
  { href: "/dashboard/branch-requests", label: m.admin.nav.branchRequests, icon: IconStore,
    caps: ["merchants.verify"] },
  // **طلباتُ تسجيل الكباتن** — من قائمة بوت الواتساب، وشارتُها عددُ الجديد.
  { href: "/dashboard/captain-applications", label: m.admin.nav.captainApplications, icon: IconSignup,
    caps: ["drivers.read"] },
  // **طلباتُ سكّر الدوام** — الكابتن لا يسكّر قبل نهاية ساعات المنصّة، فيطلب والإدارةُ تقرّر (قرارُ المالك ٢٠٢٦-١٢-٠١).
  { href: "/dashboard/shift-requests", label: m.admin.nav.shiftRequests, icon: IconHourglass,
    caps: ["drivers.read"] },
  // **طلباتُ «صاروا طلبين»** — الأجرةُ لا تزيد حتّى تقبل الإدارة (قرارُ المالك ٢٠٢٦-١٢-٠٦).
  { href: "/dashboard/split-requests", label: m.admin.nav.splitRequests, icon: IconHourglass,
    caps: ["orders.intervene"] },
  // **قبضُ مستحقّات الكباتن** — من حلّ موعدُه (أسبوعيّ/شهريّ) ومن «خلص» يوميّ (قرارُ المالك ٢٠٢٦-١٢-٠٧).
  { href: "/dashboard/captain-payouts", label: m.admin.nav.captainPayouts, icon: IconCash,
    caps: ["payouts.decide"] },
  // ══════════════════════════════════════════════════════════════════
  // **خريطةُ العمليات — «أين» لا «كم»**
  // ══════════════════════════════════════════════════════════════════
  //
  // **والجداولُ كلُّها تجيب «كم»** — وسؤالُ «أين السائقون الآن؟ وأيُّ
  // طلبٍ ينتظر بعيداً عنهم؟» **لا يُجاب بجدول.**
  //
  // **وموضعُها بعد التشغيل اليوميّ وقبل المال**: تُفتح مع الطلبات لا
  // مع التقارير.
  //
  // **والصلاحيّةُ في الخادم لا هنا** — `opsmap.Perm`. **وهذا سطرُ
  // رسمٍ فقط**، ومن رآه ولا يملك شيئاً فيه رأى صفحةَ «لا صلاحية».
  { href: "/dashboard/opsmap", label: m.admin.nav.opsMap, icon: IconZones,
    caps: ["orders.read"] },
  // **مراقبةُ حركة السائقين** (قرارُ المالك ٢٠٢٦-١١-٠٣) — بقدرتها وحدَها، **أثرٌ شخصيٌّ حسّاس**.
  { href: "/dashboard/driver-monitor", label: m.admin.nav.driverMonitor, icon: IconRoute,
    caps: ["drivers.monitor"] },
  // **الخريطة من السائقين** (قرارُ المالك ٢٠٢٦-١١-٠٣) — كثافةُ المشي وشوارعُ مرشَّحة للموافقة.
  { href: "/dashboard/map-learning", label: m.admin.nav.mapLearning, icon: IconRoute,
    caps: ["settings.general.manage"] },
  // **«طلباتُ التوسّع» قسمٌ مستقلّ** — «مو مخفيّة تحت الخريطة» (قرارُ المالك
  // ٢٠٢٦-١٠-٠٤). **وقراءتُها بـ`orders.read`** كبابها في المحرّك — قسمٌ لموظّف
  // العمليّات لا تقريرٌ للمدير (قرارُ المالك ٢٠٢٦-١٠-٠٥).
  { href: "/dashboard/expansion", label: m.admin.nav.expansion, icon: IconLocation,
    caps: ["orders.read"] },
  // **خزينةُ المنصة — أصلُ كلّ حركة.**
  //
  // **لا يُدفع لأحدٍ إلّا وخرج منها، ولا يدخل مالٌ إلّا ودخلها.** (قرارُ
  // المالك ٢٠٢٦-٠٨-٠٤.) وهي محفظةُ الحساب الحامل لها — فيراها صاحبُها
  // كشفاً كاملاً، **ويرى غيرُه محفظتَه هو.**
  //
  // **وصار قسماً موحّداً** (قرارُ المالك ٢٠٢٦-١٠-٠٤ — الخزينة): نظرةٌ عامّة · كشفٌ برصيدٍ
  // جارٍ · النقدُ والصندوق · الموافقات · صحّةُ الدفتر، **وصفحاتُ المال تُفتح منه** —
  // المصروفاتُ والأرباحُ والنقدُ والسحوباتُ والتعويضاتُ لم تعد بنوداً في القائمة.
  { href: "/dashboard/treasury", label: m.admin.treasury.title, icon: IconWallet,
    caps: ["finance.read"], activeAlso: ["/dashboard/wallet"] },
  // **وصفحاتُ المال رجعت بنوداً بالقائمة** (قرارُ المالك ٢٠٢٦-١٠-٢٧: «كل واحد قسم لحاله، نرجعهن ع
  // القائمة مشان ما نفوت من مكان لمكان») — وصفُّ روابطها شيل من رأس الخزينة.
  { href: "/dashboard/cash", label: m.admin.treasury.links.cash, icon: IconMoto,
    caps: ["finance.read"] },
  { href: "/dashboard/payouts", label: m.admin.treasury.links.payouts, icon: IconArrowOut,
    caps: ["finance.read"] },
  { href: "/dashboard/obligations", label: m.admin.treasury.links.obligations, icon: IconBalance,
    caps: ["finance.read"] },
  { href: "/dashboard/profits", label: m.admin.treasury.links.profits, icon: IconTrendUp,
    caps: ["finance.read"] },
  { href: "/dashboard/expenses", label: m.admin.treasury.links.expenses, icon: IconReceipt,
    caps: ["finance.read"] },
  // **سجلّ شام كاش اليدويّ** (قرارُ المالك ٢٠٢٦-١١-١٠) — جانبيٌّ لا يمسّ الخزينة.
  { href: "/dashboard/shamcash", label: m.admin.shamcash.title, icon: IconCash,
    caps: ["finance.read"] },
  // **طلبات شحن المحفظة بشام كاش** (٢٠٢٦-١١-٢٥) — الموظفُ يؤكّد وصولَ التحويل فتنشحن المحفظة.
  { href: "/dashboard/shamcash-topups", label: m.admin.shamcashTopups.title, icon: IconCash,
    caps: ["finance.read"] },
  // **أرصدة من بضاعة** (قرارُ المالك ٢٠٢٦-١١-١٠) — تقريرُ قراءةٍ فقط لأرصدةٍ قديمةٍ أصلُها بضاعة.
  { href: "/dashboard/goods-balances", label: m.admin.goodsBalances.title, icon: IconBalance,
    caps: ["finance.read"] },
  // **ديونُ الطلبات** (قرارُ المالك ٢٠٢٦-١١-٢٠) — ما على المنصّة للكباتن حين دُفع الطلبُ كلُّه من المحفظة.
  { href: "/dashboard/order-debts", label: m.admin.orderDebts.title, icon: IconBalance,
    caps: ["finance.read"] },
  // **والديونُ من الخزينة وحدَها** (قرارُ المالك ٢٠٢٦-١٠-٢٥: «موجود بالقائمة وبالخزينة… نخلّيه بالخزينة»).
  // **والخسائرُ والنزاعاتُ وتعويضُ البضاعة صارت تبويباتٍ في «المشاكل والتعويضات»** (٢٠٢٦-١٠-٢٥).
  { href: "/dashboard/audit", label: m.admin.audit.title, icon: IconShieldCheck,
    caps: ["audit.read"] },
  { href: "/dashboard/reports", label: m.terms.reports, icon: IconReports,
    caps: ["analytics.read"] },
  // **الأهدافُ والمكافآت** — الشاشةُ تقول من بلغ، **والمكافأةُ بيدٍ لا بمعادلة.**
  { href: "/dashboard/incentives", label: m.admin.incentives.title, icon: IconTarget,
    caps: ["finance.read"] },
  // **صفحةٌ واحدةٌ لثلاثة أشكال**: كودٌ يُكتب · ولافتةٌ تُرى · وخصمٌ
  // يُطبَّق في الدفتر. **وشاشتان لغرضٍ واحدٍ تجعلان من يبحث يفتح الاثنتين.**
  // **وبقدرتها لا بقدرة المحتوى** (قرارُ المالك ٢٠٢٦-١٠-٠٥) — قسمٌ للماليّة، ولا
  // تنال معه اللافتاتِ ولا الحملاتِ ولا البثّ.
  { href: "/dashboard/promos", label: m.admin.promos.title, icon: IconPromos,
    caps: ["offers.manage"] },
  // **جوائزُ رحّال غو** (قرارُ المالك ٢٠٢٦-١١-٢٣) — سحبٌ شهريٌّ على الدعوات، جارةُ العروض بقدرتها.
  { href: "/dashboard/prizes", label: m.admin.prizes.title, icon: IconCatGifts,
    caps: ["offers.manage"] },
  // ══════════════════════════════════════════════════════════════════
  // **مراقبةُ التشغيل — «هل النظام يعمل؟»**
  // ══════════════════════════════════════════════════════════════════
  //
  // **وبابُها القدرةُ لا اسمُ الدور** (`observability.read`): **فأيُّ
  // دورٍ يُمنَح القدرةَ غداً يرى البابَ**، ولا يُكتب اسمُه هنا.
  //
  // **وموضعُها قبل الإعدادات**: سؤالُ صحّةٍ لا سؤالُ تهيئة — **ويُفتح
  // عند الشكوى لا كلَّ يوم.**
  // **وصارت شاشةَ المراقب** (قرارُ المالك ٢٠٢٦-١٠-٠٤): سيرُ الطلبات لمن يملك
  // `orders.read` — موظّفُ العمليّات — والتفاصيلُ التقنيّةُ داخلها لـ`observability.read`.
  {
    href: "/dashboard/ops",
    label: m.admin.ops.navTitle,
    icon: IconMonitor,
    caps: ["orders.read", "observability.read"],
  },
  // **الإعداداتُ لمن يملك تعديلَ قسمٍ منها** — والأدوارُ موضوعٌ فيها (٢٠٢٦-١٠-٢٥) فتلوّنها.
  { href: "/dashboard/settings", label: m.terms.settings, icon: IconSettings,
    caps: ["settings.general.manage", "settings.financial.manage", "settings.security.manage"],
    activeAlso: ["/dashboard/roles"] },
];

/**
 * navFor ما يراه صاحبُ هذه الأدوار.
 *
 * # ولا عناوينَ مجموعاتٍ بعد اليوم
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-٠٨: «التشغيلُ اليوميّ · المال · البناءُ والإعداد —
 *  لا داعيَ لهما، احذفها من السايدبار».)
 *
 * **واثنان وعشرون بنداً مرتّبةً لا تحتاج ثلاثةَ عناوينَ تفصلها** — والترتيبُ
 * نفسُه يقول ما يهمّ: الطلباتُ أوّلاً والإعداداتُ آخراً.
 *
 * **ومعها ذهب فخٌّ كان يلزم إغلاقه**: عنوانُ المجموعة يركب أوّلَ بندٍ منها،
 * فإن حُجب البندُ عن دورٍ **ضاع العنوانُ وبقي ما تحته معلَّقاً بلا رأس** —
 * فكان يُنقل إلى أوّل من نجا. **ولا عنوانَ اليومَ فلا فخّ**، والترشيحُ سطرٌ.
 */
function navFor(
  roles: string[] | undefined,
  caps: readonly string[],
): ChromeNavItem[] {
  void roles;
  // ══════════════════════════════════════════════════════════════════
  // **كلُّ بابٍ بقدرته — ولا اسمَ دورٍ في شرطِ ظهور** (٢٠٢٦-٠٩-١٣)
  // ══════════════════════════════════════════════════════════════════
  //
  // **وكانت اثنتان وعشرون بنداً تُبوَّب بالاسم**: تسعةٌ بلا شرطٍ
  // أصلاً — **يراها كلُّ من دخل اللوحة** — **وبندا «النقد» و«الخسائر»
  // بـ`ops`**، **وهو دورٌ صفرُ حامليه في الإنتاج** (قِيس ٢٠٢٦-٠٩-١٣)،
  // **فموظّفُ `operations` لا يراهما وهما له في الورق.**
  //
  // **ودورٌ مخصَّصٌ يُنشَأ غداً بالقدرة نفسِها يرى بابَها** — **ولا
  // يُنتظَر مهندسٌ يضيف اسمَه في مصفوفة.** (وهو عقدُ المالك:
  // `NO-CODE FOR OPERATIONS`.)
  //
  // **ورؤيةُ بابٍ لا يُفتح أسوأُ من عدم رؤيته** (`R-34`) — **وقِيس
  // ثلاثةٌ منها**: سجلُّ التدقيق للماليّة، وزرُّ إغلاق التذكرة لها،
  // **وكلاهما يُردّ ٤٠٣ من المحرّك.**
  //
  // **والمحرّكُ هو الحارس** — **وهذه عينٌ لا يد** (`ADG-2`).
  const can = (c: string) => caps.includes(c);
  return ALL_NAV.filter((i) => !!i.caps && i.caps.some(can));
}

/**
 * **بابُ الهبوط — الشغلُ الأساسيُّ قبل أوّل بندٍ بالترتيب** (تدقيقُ السايدبار ٢٠٢٦-١٠-٢٧).
 *
 * كان أوّلَ ما يملكه — **فموظّفُ الماليّة يهبط على «المشاكل والتعويضات»** لأنّها قبل الخزينة
 * بالترتيب، وشغلُه الخزينة. **فالرئيسيّةُ ثمّ الطلباتُ ثمّ الخزينة**، وإلّا أوّلُ ما يملك.
 */
const LANDING_ORDER = ["/dashboard", "/dashboard/orders", "/dashboard/treasury"];
function landingFor(nav: ChromeNavItem[]): ChromeNavItem | undefined {
  for (const href of LANDING_ORDER) {
    const hit = nav.find((i) => i.href === href);
    if (hit) return hit;
  }
  return nav[0];
}

export default function DashboardLayout({ children }: { children: React.ReactNode }) {
  const { user, capabilities, capsLoaded, loading, logout } = useAuth();
  const router = useRouter();
  const pathname = usePathname();
  const nav = useMemo(() => navFor(user?.roles, capabilities), [user?.roles, capabilities]);

  // **عدّادُ «المضافُ حديثاً» على بند السوق** (قرارُ المالك ٢٠٢٦-١٠-٠٤) —
  // ما أُضيف بعد آخر فتحٍ للسوق، **ويختفي حين يُفتح.** (إضافةٌ من دفعة السوق.)
  const canMarket = capabilities.includes("market.manage");
  const canFinance = capabilities.includes("finance.read");
  const { data: marketNew } = useLiveData<{ count: number }>(
    () => (canMarket ? api("/api/v1/admin/market/new-count") : Promise.resolve({ count: 0 })),
    ["menu", "market_seen"],
    [canMarket],
  );
  const inMarket = pathname.startsWith("/dashboard/sections");
  // **عدّادُ الطوارئ المفتوحة** (قرارُ المالك ٢٠٢٦-١٠-٠٤ — غرفةُ الطوارئ): **ويحمرّ فوراً**
  // إن كان فيها طارئٌ ما استلمه حدا (`unacked`) — قرارُ المالك ٢٠٢٦-١٠-٢٧؛ كان ينتظر مهلةَ
  // `ops.emergency_unacked_red_min`، والمهلةُ باقيةٌ لسطر الغرفة ودبّوس الخريطة.
  const canEmergencies = capabilities.includes("emergencies.manage");
  // **ويُعاد السؤالُ كلَّ دقيقة** — احتياطاً لحدثٍ فات.
  const [minuteTick, setMinuteTick] = useState(0);
  useEffect(() => {
    if (!canEmergencies) return;
    const t = window.setInterval(() => setMinuteTick((x) => x + 1), 60_000);
    return () => window.clearInterval(t);
  }, [canEmergencies]);
  const { data: emergencyCount } = useLiveData<{ open: number; unacked: number; stale: number }>(
    () =>
      canEmergencies
        ? api("/api/v1/admin/emergencies/count")
        : Promise.resolve({ open: 0, unacked: 0, stale: 0 }),
    ["emergency"],
    [canEmergencies, minuteTick],
  );
  // **معالمُ السائقين بانتظار الموافقة** (قرارُ المالك ٢٠٢٦-١١-٠٥: «عم يبعثو معالم بس انا ماعم
  // يوصلني شي») — شارةٌ على «الخريطة من السائقين» **تتحدّث مع كلّ معلمٍ يصل** (`touch("landmark")`).
  const canLandmarks = capabilities.includes("settings.general.manage") && capabilities.includes("orders.read");
  const { data: landmarkCount } = useLiveData<{ pending: number }>(
    () =>
      canLandmarks
        ? api("/api/v1/admin/ops-map/landmark-suggestions/count")
        : Promise.resolve({ pending: 0 }),
    ["landmark"],
    [canLandmarks],
  );
  // **طلباتُ الفروع بانتظار الموافقة** — شارةُ بندها، وتتحدّث مع كلّ طلبٍ يصل.
  const canBranches = capabilities.includes("merchants.verify");
  const { data: branchCount } = useLiveData<{ pending: number }>(
    () =>
      canBranches
        ? api("/api/v1/admin/branch-requests/count")
        : Promise.resolve({ pending: 0 }),
    ["branch_request"],
    [canBranches],
  );
  // **طلباتُ تسجيل الكباتن الجديدة** — شارةُ بندها.
  const canCaptainApps = capabilities.includes("drivers.read");
  const { data: captainAppCount } = useLiveData<{ new: number }>(
    () =>
      canCaptainApps
        ? api("/api/v1/admin/captain-applications/count")
        : Promise.resolve({ new: 0 }),
    ["captain_application"],
    [canCaptainApps],
  );
  const navShown = useMemo(
    () =>
      nav.map((i) => {
        if (i.href === "/dashboard/sections")
          return { ...i, badge: inMarket ? 0 : (marketNew?.count ?? 0) };
        if (i.href === "/dashboard/map-learning") return { ...i, badge: landmarkCount?.pending ?? 0 };
        if (i.href === "/dashboard/branch-requests") return { ...i, badge: branchCount?.pending ?? 0 };
        if (i.href === "/dashboard/captain-applications") return { ...i, badge: captainAppCount?.new ?? 0 };
        if (i.href === "/dashboard/emergencies")
          return {
            ...i,
            badge: emergencyCount?.open ?? 0,
            badgeTone: (emergencyCount?.unacked ?? 0) > 0 ? ("danger" as const) : undefined,
          };
        return i;
      }),
    [nav, marketNew, inMarket, emergencyCount, landmarkCount, branchCount, captainAppCount],
  );

  useEffect(() => {
    if (!loading && capsLoaded && !canAccessPanel(user, capabilities))
      router.replace("/adminrahalgo");
  }, [user, capabilities, capsLoaded, loading, router]);

  // ══════════════════════════════════════════════════════════════════
  // **ومن هبط على بابٍ لا يملكه يُنزَل على أوّلِ ما يملك**
  // ══════════════════════════════════════════════════════════════════
  //
  // **و«الرئيسيّة» تنادي `/admin/overview` فتُردّ ٤٠٣** لمن لا يملك
  // `platform.overview` — **فمن هبط عليها رأى عطباً لا شاشة.**
  //
  // **والشرطُ من القائمة لا من اسم دور**: **ما ليس في قائمته لا
  // يملكه** — **ودورٌ مخصَّصٌ يُنشَأ غداً يُنزَل على بابه بلا سطرٍ
  // يُكتب له.**
  // **وكلَّ مرّةٍ لا أوّلَها فقط**: الصفحةُ لا تُرسَم ما دام البابُ ليس له
  // (`mustLand` تحت)، فبابٌ ثانٍ يُفتح برابطٍ مباشر يُحوَّل كذلك ولا يبقى
  // على شاشة الإقلاع. **ولا حلقة**: الوجهةُ من قائمته.
  useEffect(() => {
    if (loading || !capsLoaded) return;
    const first = landingFor(nav);
    // **والردُّ لبابٍ في القائمة لا يملكه وحدَه** (تدقيقُ اللوحة ٢٠٢٦-١٠-٠٣): كان الشرطُ «ليس في
    // قائمته» فرُدّ كلُّ بابِ تفصيلٍ — ملفُّ حساب، متجر، قسم، حسابي، الإشعارات — **إلى الرئيسيّة عند
    // أوّل فتحٍ في الجلسة**: الضغطةُ الأولى على ملفٍّ «لا تفعل شيئاً»، والتحديثُ يرمي إلى البيت.
    // **وأبوابُ التفصيل يحرسها المحرّك** (٤٠٣) كما يحرس كلَّ باب.
    if (!first || !ALL_NAV.some((i) => i.href === pathname)) return;
    if (nav.some((i) => i.href === pathname)) return;
    router.replace(first.href);
  }, [loading, capsLoaded, pathname, nav, router]);

  // **ولا حكمَ بالغياب قبل وصول القدرات** — **وإلّا رُدَّ صاحبُ
  // القدرةِ إلى الباب ثمّ أُدخِل، فيرى وميضَ رفضٍ لا معنى له.**
  // **وصفحةٌ لا يملكها الدورُ لا تُرسَم قبل التحويل** (فحصُ المتصفّح
  // ٢٠٢٦-١٠-٠٥): كانت الرئيسيةُ تُركَّب لحظةً عند المالية والدعم فتنادي
  // `overview` و`settings` فيردّها المحرّكُ ٤٠٣ — **ضجيجٌ وأخطاءُ طرفيّةٍ
  // في كلّ دخول.** فتبقى شاشةُ الإقلاع حتى يصل التحويل.
  const mustLand =
    !!landingFor(nav) && ALL_NAV.some((i) => i.href === pathname) && !nav.some((i) => i.href === pathname);

  if (loading || !capsLoaded || !canAccessPanel(user, capabilities) || mustLand) {
    return (
      <BootScreen />
    );
  }

  return (
    <PasswordGate>
    {/* **وشارةُ المحفظة عادت.**

        كانت القاعدةُ: «موظّفو المنصة لا محافظ لهم — وشارةٌ برصيد صفرٍ تَعِد
        بما لا يملكه صاحبها» (R-34). **وكانت صحيحةً يومَها**: المحفظةُ تُنشأ
        عند أوّل حركة، وحسابُ الأدمن لا يقبض ولا يُخصم منه.

        **وقد بطل سببُها**: صار لكلّ حسابٍ محفظةٌ تُخلق معه، وصارت محفظةُ
        الأدمن هي خزينةَ المنصة — **فالرقمُ فيها أهمُّ رقمٍ في اللوحة**، لا
        صفراً يُخفى. (قرارُ المالك ٢٠٢٦-٠٨-٠٤.)

        **والشريطُ يبقى خريطةَ ما يملكه المستخدم** — والقاعدةُ لم تُنقض، بل
        صار المستخدمُ يملك.

        **والرصيدُ يفتح كشفَ الخزينة، وبجانبه المتوقَّعُ في الدرج** (قرارُ المالك
        ٢٠٢٦-١٠-١٥) — وصفحةُ «محفظتي» أُزيلت: الخزينةُ هي محفظةُ الأدمن، وكشفُها
        في قسمها. **وشريحةُ الدرج لمن يملك `finance.read`** — يقرّرها المحرّكُ في الملخّص. */}
    <DashboardChrome
      /* **وشريحتا المال لمن يملك `finance.read` وحدَه** (تدقيقُ الشريط ٢٠٢٦-١٠-٢٧) — كانت «محفظة
         المنصة» تظهر لموظّف الدعم فيضغطها فيُردّ إلى أوّل بابه: زرٌّ ميت. **والرقمُ رصيدُ الخزينة
         نفسِها** (`treasury_balance`) لا محفظةُ الفاتح. */
      walletHref={canFinance ? "/dashboard/treasury?tab=statement" : undefined}
      drawerHref={canFinance ? "/dashboard/treasury?tab=cashbox" : undefined}
      treasuryMode
      /* **و`brand` تسميةٌ احتياطيّةٌ للوحة لا اسمُ المنصة** — تُعرض حين
         لا يكون الاسمُ مضبوطاً في الإعدادات، **وتُقرأ للقارئ الصوتيّ على
         زرّ القائمة.** (قرارُ المالك ٢٠٢٦-٠٨-٠٦.) */
      brand={m.admin.nav.dashboard}
      /* **ولا علامةَ في رأس سايدبار الإدارة** (قرارُ المالك ٢٠٢٦-٠٨-٠٨).
         من يفتحها يفتحها عشرَ مرّاتٍ في اليوم، **فالعلامةُ تقول له ما
         يعرف** وتأخذ سطراً من قائمةٍ طويلة. **وتبقى في البوّابات الأربع.** */
      showBrand={false}
      nav={navShown}
      pathname={pathname}
      homeHref="/dashboard"
      accountHref="/dashboard/account"
      api={api}
      mediaUrl={mediaUrl}
      Link={Link}
      // **وقناةُ البثّ مُشتَقّةٌ من تهيئة التشغيل** — دورةُ ٧١و:
      // **وكان العنوانُ يُخبَز وقتَ البناء.**
      wsUrl={wsBase()}
      token={tokenStore.access}
      notificationsHref="/dashboard/notifications"
      phone={user?.phone}
      /* **ولا زرَّ «تسوّق» هنا** — (قرارُ المالك ٢٠٢٦-٠٨-٣١: «احذف زرَّ
         تسوّق من لوحة الإدارة»).

         **وكان أُضيف ٢٠٢٦-٠٨-١٠** («وصاحبُ المنصّة أيضاً، والموظّفون
         أيضاً») ليرى صاحبُ المنصّة ما يراه زبائنُه. **وصار للزبون
         تطبيقُه** — والويبُ للإدارة والموظّفين وحدَهم. */
      onLogout={() => {
        logout();
        router.replace("/adminrahalgo");
      }}
    >
      {/* **شريطُ الطوارئ أعلى كلّ صفحة** (قرارُ المالك ٢٠٢٦-١٠-٠٤) — لمن يملكها. */}
      {/* **وشريطُ تعطّل الخادم لكلّ موظّف** (قرارُ المالك ٢٠٢٦-١٠-٠٤ — «مراقبة التشغيل»). */}
      <OutageBanner
        canOpen={capabilities.includes("orders.read") || capabilities.includes("observability.read")}
      />
      {/* **وهو الموضعُ الوحيدُ لشريط الطوارئ** — كان يُرسم ثانيةً في لوحة الطلبات لمن لا يملك الدعم (دفعةُ التصميم ١). */}
      {capabilities.includes("emergencies.manage") && <EmergencyBanner />}
      {/* **`data-admin` يحصر شكلَ اللوحة الجديد فيها** — `/shop` و`/store` لا يحملانه (دفعةُ التصميم ١). */}
      <div data-admin>{children}</div>
    </DashboardChrome>
    </PasswordGate>
  );
}
