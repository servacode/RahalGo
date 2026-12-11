"use client";

import { amountText } from "@/lib/store/deliveries";
import { fmtUsd } from "@rahalgo/i18n";
import { useCallback, useEffect, useState, useRef } from "react";
import dynamic from "next/dynamic";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import {
  getMessages,
  defaultLocale,
  fmtNum,
  fmtMoney,
  fmtDateTime,
  fmtTime,
  fmtSpan, errorText, damascusDay, storeLabel } from "@rahalgo/i18n";
import {
  BrandMark,
  OrderRef,
  Money,
  Pagination,
  Alert,
  IconEdit,
  IconAdd,
  IconMinus,
  IconDelete,
  useLiveEvent,
  useLiveStatus,
  Button,
  Input,
  Textarea,
  Chips,
  Badge,
  Modal,
  DataView,
  type DataColumn,
  OrderTrackH,
  IconOrder,
  IconPrint,
  IconSearch,
  IconSuccess,
  IconError,
  IconClose,
  IconHourglass,
  IconRoute,
  IconBell,
  IconKey,
  IconUser,
  IconMoto,
  IconCart,
  IconBag,
  IconCatOther,
  IconLocation,
  IconStore,
  IconCamera,
  IconPhone,
  IconWhatsApp,
  IconChat,
  IconCheck,
  IconReturn,
  IconSwap,
  IconWarning,
  Invoice,
  invoiceLineText,
  invoiceOrder,
  FormActions,
  SearchSelect,
  Radio,
  LoadingState,
  Stars,
  Select,
  Checkbox,
} from "@rahalgo/ui";
import { api, apiFile, ApiError, mediaUrl } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useRinger } from "@/lib/ringer";
import { PageHero } from "@/components/admin/PageHero";
import { Tile, type TileTone } from "@/components/admin/DashParts";
import { AutoModeToggle } from "@/components/admin/AutoModeToggle";
import { DoorPanel, type DoorView } from "./DoorPanel";
import { TransferPanel } from "./TransferPanel";
import { AssignDialog } from "./AssignDialog";
import { GoodsBox } from "./GoodsBox";
import { OrderDetailPanel } from "./OrderDetailPanel";
import { OrderChatModal } from "./OrderChat";
import { payerIsCash, payerLabel, payerOf } from "./payer";
import { WaiveCommissionDialog, WAIVE_ROUTE } from "./WaiveCommissionDialog";
import { FixCommissionDialog, SC, StoreCommissionBadge, useCanFixCommission, type StoreCommissionAnswer } from "./StoreCommission";
import { OrderEditor } from "./OrderEditor";
import { FeeEditor } from "./FeeEditor";
import { GoodsEditor } from "./GoodsEditor";
import { FeeRequestBox, type FeeRequestBrief } from "./FeeRequestBox";
import { LiveShareStats } from "./LiveShareStats";
import { EditRequestBox } from "./EditRequestBox";
import {
  AmanahPointsSection,
  CommissionSection,
  CustomerSection,
  DriveLine,
  EtaSection,
  RouteLine,
  Box,
  StoreSection,
  hasPickupSection,
  type OrderPart,
} from "./CardSections";
import { useCanCall } from "@/lib/policy";
import {
  BoardCounters,
  COUNTER_FILTERS,
  DriverLine,
  OfferLine,
  AgeBadge,
  SoundButton,
  minutesSince,
  toWhatsAppWeb,
  useNow,
  type NewOrder,
} from "./BoardWidgets";
import { PartsSection } from "./PartsBoxes";

const ExtPickMap = dynamic(() => import("@rahalgo/ui/map").then((mod) => mod.PickMap), { ssr: false });
import { SHAMCASH_LABEL, shamcashText, type ShamcashBoard } from "./ShamcashLine";
import { CustomPhotoGrid } from "@/components/CustomPhotos";

const m = getMessages(defaultLocale);

// ---------- الأنواع ----------

/** رسالةُ المتجر كما يبنيها الخادم — نصّاً ورابطاً معاً، فلا يفترقان. */
type MerchantMessage = {
  text: string;
  phone: string;
  /** رابطُ واتساب جاهزاً — فارغٌ إن كان رقمُ المتجر غيرَ صالح */
  wa_link: string;
  /** أمُهيَّأةٌ بوّابةُ الرسائل النصّية؟ */
};

interface DriverRow {
  id: string;
  full_name: string;
  phone: string;
  status: string;
  on_shift: boolean;
  open_orders: number;
  /**
   * **آخرُ موضعٍ وصل منه** — وفارغٌ يعني «لم يصل قطّ».
   *
   * **(قِيس ٢٠٢٦-٠٩-٠٢: المحرّكُ يعرفه ويحجب الشائخَ عن الطلبات
   *  الآليّة، واللوحةُ لا تراه — فيُسنَد إليه بيد.)**
   */
  last_location_at?: string | null;
}

interface OrderRow {
  id: string;
  number: number;
  customer_phone: string;
  /**
   * **هاتفُ الزبون مخفيّاً جزئيّاً** — لمن لا يملك `orders.customer_details.read`
   * (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٣). **ويحجبه الخادمُ لا الشاشة.**
   */
  customer_phone_masked?: string;
  customer_name: string;
  /** **مسارُ المكتب** — يحسبه المحرّك، **ولا يُطوى كما يُطوى للزبون.** */
  ops_stages?: string[];
  ops_stage_at?: number;
  /** **متى دخل كلَّ مرحلة** — بترتيب `ops_stages`، والفارغُ لم يُبلَغ. */
  ops_stage_times?: (string | null)[];
  /**
   * **أتجاوز الانتقالُ إلى كلّ مرحلةٍ مهلتَه** — والفارغُ «لا حكم».
   *
   * **والحكمُ من المحرّك لا من الشاشة** — المهلُ إعداداتٌ يضبطها المالك،
   * **وشاشةٌ تقارنُ بأرقامٍ عندها تخالف شاشةً أخرى** فيقرأ اثنان حكمين
   * على طلبٍ واحد.
   */
  ops_stage_late?: (boolean | null)[];
  closed_at?: string | null;
  merchant_name: string;
  /** **هاتفُ صاحب المتجر** — للمكتب، زرُّ اتّصالٍ جنب المتجر (٢٠٢٦-١١-٠٣). */
  merchant_phone?: string;
  merchant_id: string;
  driver_phone: string | null;
  /** **نوعُ الطلب** — `custom` طلبٌ خاصٌّ بلا متجر. */
  kind?: string;
  /** ما طلبه الزبونُ بلفظه — في الخاصّ وحدَه. */
  custom_request?: string;
  /** صورُ قائمة الزبون أو الغرض (٢٠٢٦-١١-١١) — روابطُ موقَّعة. */
  custom_photos?: string[];
  /** **«لدي توصيلة»**: ما يحمله السائق، ومن يدفع الأجرة (٢٠٢٦-١٠-١٢). */
  parcel_note?: string;
  fee_payer?: string;
  /**
   * **«توصيل» أو «إحضار»** (قرارُ المالك ٢٠٢٦-١٠-١٥) — وفي الإحضار العنوانُ مكانُ الاستلام
   * والمتجرُ الوجهة.
   */
  delivery_mode?: string;
  /** **ما يقبضه السائقُ من المستلِم للمتجر** — عرضٌ لا يدخل الحساب (٢٠٢٦-١٠-١٥). */
  collect_amount?: number | null;
  /**
   * **«إحضار»: ما دفعه السائقُ فعلاً بمكان الاستلام وحالُ موافقة المتجر** (قرارُ المالك ٢٠٢٦-١٠-١٦) —
   * `pending` · `approved` · `rejected`. خارجَ الحساب كالتقدير.
   */
  fetch_amount?: number | null;
  fetch_amount_version?: number;
  fetch_amount_status?: string;
  /** **عملةُ المبلغين** — «USD» بالسنتات (٢٠٢٦-١٠-٢٠). */
  amount_currency?: string;
  /** **ما وُثّق ولم يُحاسَب** — تهمّ الإدارةَ وإن لم تأخذ منها شيئاً. */
  custom_goods_amount?: number | null;
  /** **ثمنُ البضاعة بالدولار بالسنتات** — غيرُ فارغٍ ⇒ `custom_goods_amount` صفر والمجاميعُ ليرةٌ للأجرة وحدَها. */
  custom_goods_usd?: number | null;
  /** **للعمليات**: سعرُ الصرف (ل.س لكلّ دولار) لحظةَ تأكيد الزبون، ومعادلُ الليرة المستعمل للعمولة والحدود. */
  goods_fx_rate?: number | null;
  goods_usd_syp?: number;
  custom_fee?: number | null;
  /** **إعفاءُ عرض التوصيل المجانيّ** — ما لا يدفعه الزبونُ من الأجرة (٢٠٢٦-١٠-٢٦). */
  free_waived?: number;
  /** **نسخةُ العرض** — تُرفع مع كلّ تعديلٍ ماليّ، وبها يُعرف تأكيدٌ شاخ. */
  quote_version?: number;
  /** متى أكّد الزبونُ المبلغ — وفارغٌ يعني «لم يؤكّد بعد». */
  quote_confirmed_at?: string | null;
  /** المبلغُ الذي أكّده الزبون. */
  quote_confirmed_total?: number | null;
  /** أيَّ نسخةٍ أكّد — فإن خالفت الحاليّةَ فالتأكيدُ لاغٍ. */
  quote_confirmed_version?: number | null;
  /** **الزبونُ رفض السعرَ الجديد** (قرارُ المالك ٢٠٢٦-١٠-١٥) — والمكتبُ يقرّر. */
  quote_rejected_at?: string | null;
  /** المحجوزُ من محفظة الزبون لهذا العرض — وصفرٌ يعني «لا حجز». */
  custom_reserved_amount?: number;
  /** من يحدّد أجرةَ التوصيل — الإدارةُ أو السائق. */
  custom_fee_source?: "driver_defined" | "admin_defined";
  /** أجرةُ المنصة المُثبَّتة حين تحدّدها الإدارة — وفارغٌ يعني «لا تثبيت». */
  custom_fee_snapshot?: number | null;
  /** **أمانةٌ أم مشتريات** (٢٠٢٦-١٠-٠٣). */
  custom_mode?: string;
  /** **ثمنُ البضاعة لم يُوثَّق بعد** — صفرٌ ينتظر الشراء. */
  custom_goods_pending?: boolean;
  /** **المتجرُ التابعُ في المشتريات** (قرارُ المالك ٢٠٢٦-١٠-١٥) — وفراغٌ: لا ربط. */
  partner_merchant_id?: string;
  partner_merchant_name?: string;
  /** **«من متجر غير تابع لنا»** (قرارُ المالك ٢٠٢٦-١٠-٢٩) — المتجرُ الذي كان منه الطلبُ قبل قلبه مشتريات. */
  ext_store_merchant_name?: string;
  ext_store_at?: string | null;
  ext_store_reason?: string;
  /** **أصلُ الطلب** — `whatsapp` لطلبٍ كتبه المكتبُ من رسالة واتساب (قرارُ المالك ٢٠٢٦-١١-٠٥). */
  origin?: string;
  /** **«أمانة من شخص» بالواتساب** (٢٠٢٦-١١-١٢) — صندوقا «الاستلام من» و«التسليم لـ». */
  /** **«أبعت» أم «أستقبل»** (قرارُ المالك ٢٠٢٦-١١-١٩). */
  amanah_direction?: string;
  wa_amanah?: boolean;
  /** **أنقطةُ التسليم معروفة؟** — خطأٌ: الموقعُ لم يصل بعد. */
  dropoff_known?: boolean;
  /** **من كتب طلبَ الواتساب** من الموظّفين. */
  created_by_name?: string;
  /** **متجرٌ من متاجرنا نُسخ على طلب الواتساب** — أثرٌ لا ربط. */
  pickup_merchant_id?: string;
  /** نسبتُه ملقوطةً لحظةَ الربط. */
  partner_commission_percent?: number | null;
  /** **بمنزلتين** (١٫٥) — والصحيحةُ مقرَّبة (٢٠٢٦-١٠-١٨). */
  partner_commission_percent_exact?: number | null;
  /** ما دفعه السائقُ للمتجر — يُكتب عند التسليم. */
  custom_store_paid?: number | null;
  /** **ما يصل السائقَ من الأجرة** — والباقي حصّةُ المنصّة (٢٠٢٦-١٠-١٣). */
  driver_fee?: number;
  /** أللسائق أن يعدّل الأجرةَ المُثبَّتة. */
  custom_driver_may_change_fee?: boolean;
  /** متى استُلمت البضاعة — وبه يُقفل السعرُ على الخفض بعده. */
  picked_up_at?: string | null;
  /** **أوقاتُ الطلب** — لسطر «كيف مشى» في كرت السجلّ. */
  accepted_at?: string | null;
  ready_at?: string | null;
  delivered_at?: string | null;
  /** **صاحبُ الأمانة** — اسمُه ورقمه. */
  holder_name?: string;
  holder_phone?: string;
  driver_name: string | null;
  /** **آخرُ ظهورٍ للسائق** — متى وصل آخرُ موضعٍ منه، وفارغٌ «لم يظهر». */
  driver_seen_at?: string | null;
  /** من عُرض عليه الطلبُ ولم يقبل بعد — **يُعرض ما دام العرضُ حيّاً.** */
  offered_driver_name: string | null;
  /** إثباتُ التسليم — صورةٌ ومسافةٌ ووقت. */
  proof_url?: string | null;
  proof_taken_at?: string | null;
  /** بُعدُ موضع التسليم عن عنوان الزبون — و`-1` تعني «لا موضعَ محفوظ». */
  proof_meters?: number;
  /** طولُ المشوار من المتجر إلى الباب — **بالمتر، وسالبٌ يعني «لا يُعرف»**. */
  leg_m?: number;
  /** **نقطةُ الزبون** — زرُّ الخريطة في قسمه (٢٠٢٦-١١-٠٣). */
  lat?: number | null;
  lng?: number | null;
  /** **نقطةُ الاستلام وعنوانُ المتجر المفصّل** — للمكتب وحدَه (٢٠٢٦-١١-٠٣). */
  pickup_lat?: number | null;
  pickup_lng?: number | null;
  pickup_address?: string;
  /** **زمنا الطريق كما قالتهما الخريطة** — للمتجر لحظةَ الإسناد، وللباب لحظةَ الاستلام. */
  to_store_eta_sec?: number | null;
  to_door_eta_sec?: number | null;
  /** **أقسامُ الطلب من أكثر من متجر** (٢٠٢٦-١١-٠٦) — غائبٌ في طلب المتجر الواحد فيبقى صندوقُه كما كان. */
  parts?: OrderPart[];
  /** كم كان بين السائق ونقطة الاستلام — **جوابُ «لماذا هذا السائق؟»**. */
  driver_to_pickup_m?: number;
  /** **كم بين السائق وباب الزبون الآن** — بعد الاستلام أو حين لا متجرَ معروف. */
  driver_to_drop_m?: number;
  proof_skip_reason?: string;
  proof_mocked?: boolean;
  /** متى حُوِّل الطلب إلى المتجر — فارغٌ يعني لم يُحوَّل بعد */
  sent_to_merchant_at: string | null;
  /** متى نزل إلى طابور السائقين — ومنه تُقاس مهلةُ زرّ الإسناد */
  dispatched_at: string | null;
  /** لماذا لا يلتقطه أحد — **وفارغٌ حين لا مشكلة**. */
  blocked_reason?: string;
  /** **حالُ باب الزبون** — يرسله المحرّكُ لطلبٍ عند الباب وحدَه. */
  door?: DoorView;
  /**
   * **ما يحتاجه المكتبُ وحدَه** (`orders.BoardInfo`) — سببُ العلوق ومنذ متى،
   * والعرضُ الحيّ، وسقفُ تعويض المتجر، و«استلمتها».
   */
  board?: BoardInfo;
  /** مصيرُ بضاعة طلبٍ فشل — فارغٌ يعني لم يُحسم بعد */
  goods_settled_to: "merchant" | "platform" | null;
  /** أيستردّ كلُّ مصدرٍ في هذا الطلب بضاعتَه — سياسةُ متجرٍ لا قاعدةُ منصة. */
  merchant_accepts_returns: boolean;
  /**
   * **مشوارُ إرجاع البضاعة** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — إلى المكتب أو المتجر،
   * **وفارغٌ لطلبٍ لم تُعَد بضاعتُه.**
   */
  return_to?: "office" | "store" | null;
  /** **متى ضغط السائقُ «سلّمت البضاعة»** — وفارغٌ مع `return_to`: في الطريق. */
  goods_handed_at?: string | null;
  /** أجرُ السائق — تقديرٌ قبل التسليم وواقعٌ بعده، من مصدر الحساب نفسه */
  status: string;
  payment_method: "cash" | "wallet";
  subtotal: number;
  delivery_fee: number;
  discount: number;
  total: number;
  wallet_paid: number;
  cash_due: number;
  /** **عمولةُ المنصّة من المتجر ونسبتُها وما يدفعه السائقُ للمتجر** — للّوحة (٢٠٢٦-١٠-٢٦). */
  platform_commission?: number;
  /** **العمولةُ كما خُزّنت للطلب المسلَّم، وما مُحي منها** — لكرت السجلّ (٢٠٢٦-١٠-٣٠). */
  commission_taken?: number;
  commission_waived?: number;
  store_commission?: StoreCommissionAnswer | null;
  commission_percent_exact?: number;
  merchant_net?: number;
  pay_merchant?: number;
  /** **ما يدفعه السائقُ لكلّ متجر** — والدولارُ (`currency: "USD"`) بالسنتات ولا يدخل `pay_merchant` بالليرة. */
  pay_merchants?: { merchant_name: string; amount: number; currency?: string }[];
  promo_code: string | null;
  address_text: string;
  /** **اسمُ منطقة التوصيل** — يُعرض بجانب العنوان. */
  zone_name?: string | null;
  notes: string;
  cancel_reason: string;
  /** الدورُ الذي أنهى الطلب — يُقرأ ولا يُرسَل. */
  ended_by?: string;
  fail_reason?: string;
  fault?: string;
  created_at: string;
  items?: {
    id: string;
    name: string;
    unit_price: number;
    qty: number;
    note: string;
    options: { group: string; name: string; price_delta: number }[];
    /** **مشروبُ بندٍ آخر** (`drink_for`، ٢٠٢٦-١٠-٣٠) — سطرٌ بعد صنفه. */
    drink_for?: string | null;
    /** **رجّعه الزبونُ بعد الاستلام** (٢٠٢٦-١١-٠٣) — سعرُه صفر وحقُّ المتجر باقٍ. */
    returned?: boolean;
  }[];
  events?: {
    from_status: string;
    to_status: string;
    note: string;
    created_at: string;
  }[];
}

interface BoardInfo extends ShamcashBoard {
  alert_reason: string;
  alert_since: string | null;
  emergency_open: boolean;
  offer_expires_at: string | null;
  offer_passed: number;
  goods_cost: number;
  store_compensated: number;
  seen_at: string | null;
  /** **سُلّم بكود التسليم فعلاً** — من الطلب نفسِه لا من الإعداد الحاليّ (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧). */
  delivered_by_code?: boolean;
  /** **علاماتُ كرت السجلّ** (٢٠٢٦-١٠-٣٠) — تقييمُ الزبون، والشكاوى، والتحويل، والتأخير. */
  platform_stars?: number | null;
  driver_stars?: number | null;
  cases?: number;
  transferred?: boolean;
  late?: boolean;
  /** **مالُ الطلب واسمُ من أنهاه** — لكرت السجلّ وحدَه (`FillHistory`، ٢٠٢٦-١٠-٣٠). */
  money?: {
    rep: number;
    platform: number;
    lines: number;
    offer_platform: number;
    offer_merchant: number;
  };
  ended_by_name?: string;
  /** **طلب تعديل من الكابتن بانتظار المكتب — من إمتى** (قرارُ المالك ٢٠٢٦-١١-١٠). */
  edit_request_at?: string | null;
  /** **طلب أجرة من الكابتن بانتظار المكتب** (قرارُ المالك ٢٠٢٦-١١-١٨) — طلب الواتساب. */
  fee_request?: FeeRequestBrief | null;
}

/** **إعداداتُ اللوحة من الخادم** (`GET /orders/board`) — لا من `/settings` (المشكلة ٣٢). */
interface BoardMeta {
  manual_assign_after_min: number;
  offer_timeout_sec: number;
  orders_mode: string;
  cash_ban_days: number;
  stale_location_minutes: number;
  /** **يومُ الحساب الآن** — يبدأ بساعة فتح الدوام، والسجلُّ يفلتر به (`account_day_start`). */
  today?: string;
  day_start_hour?: number;
  /** **إعدادا التسليم من اللوحة** — لا من `/settings` (يُردّ ٤٠٣ لمن لا يملكها). */
  require_delivery_photo?: boolean;
  delivery_code_required?: boolean;
}

interface OrderPage {
  orders: OrderRow[];
  /**
   * **كم طلباً في كلّ حال** — لبطاقات السجلّ، وغائبٌ في شاشة العمل.
   *
   * **ولا يتبع مُرشِّحَ الحال** — وإلّا صارت البقيّةُ أصفاراً بعد أوّل
   * ضغطة، **وصفرٌ يكذب أسوأُ من رقمٍ غائب.**
   */
  counts?: Record<string, number>;
  total: number;
  page: number;
  per_page: number;
}

interface Alert {
  order_id: string;
  number: number;
  status: string;
  merchant_name: string;
  customer_phone: string;
  /** **مخفيّاً لمن لا يملك تفاصيلَ الزبون** — يحجبه الخادم (تدقيقُ الطلبات ٢٠٢٦-١٠-٢٧). */
  customer_phone_masked?: string;
  reason: "emergency" | "no_accept" | "not_sent" | "wa_pickup" | "no_driver" | "too_long";
  minutes: number;
  /** **منذ متى يصدق السبب** — والدقائقُ تُعدّ منه حيّةً (المشكلة ١٩). */
  since?: string;
}

const STATUS_LABELS: Record<string, string> = m.orders.status;
const ENDED_BY: Record<string, string> = m.admin.ordersPage.endedBy;
const O_DONE = m.admin.ordersPage.completed;

/** **كم استغرق الطلبُ** من إنشائه إلى تسليمه — «٣٢ د» أو «١ س ١٥ د». */
function tookText(from: string, to: string): string {
  const mins = Math.max(0, Math.round((new Date(to).getTime() - new Date(from).getTime()) / 60000));
  const h = Math.floor(mins / 60);
  const text = h > 0 ? O_DONE.hm.replace("{h}", fmtNum(h)).replace("{m}", fmtNum(mins % 60)) : O_DONE.m.replace("{m}", fmtNum(mins));
  return O_DONE.took.replace("{t}", text);
}

/** **يومٌ بالتقويم مزاحاً بأيّام** — `YYYY-MM-DD` بلا منطقةٍ زمنيّة (يومُ الحساب من الخادم). */
function shiftDay(day: string, by: number): string {
  const [y, mo, d] = day.split("-").map(Number);
  if (!y || !mo || !d) return day;
  return new Date(Date.UTC(y, mo - 1, d + by)).toISOString().slice(0, 10);
}

/** **أقسامُ بطاقة اللوحة** — نصوصُها (قرارُ المالك ٢٠٢٦-١١-٠٣، `CardSections.tsx`). */
const CARD = m.admin.ordersPage.card;
const ACTION_LABELS: Record<string, string> = m.admin.ordersPage.actions;

/**
 * **أيقونةُ كلِّ انتقال** — الصورةُ تسبق الكلمة في زرّ البطاقة (طلبُ المالك ٢٠٢٦-١١-٠٣).
 * وما لم يُذكر هنا يأخذ الأيقونةَ العامّة فلا يخرج زرٌّ بلا رمز.
 */
type BtnIcon = React.ComponentType<{ size?: number; className?: string }>;

const ACTION_ICONS: Record<string, BtnIcon> = {
  accepted: IconCheck,
  rejected: IconClose,
  preparing: IconHourglass,
  dispatching: IconMoto,
  at_pickup: IconStore,
  picked_up: IconBag,
  on_the_way: IconRoute,
  at_dropoff: IconLocation,
  delivered: IconSuccess,
  failed: IconWarning,
  cancelled: IconClose,
  refunded: IconReturn,
};

/**
 * **محتوى زرّ البطاقة: أيقونةٌ وكلمةٌ في سطرٍ واحد** — والكلمةُ تنزل لسطرين على الجوّال
 * (الخلية ضيّقة) وتُقصّ بعدهما ولا تفيض، **والأيقونةُ لا تنضغط.**
 */
function BtnLabel({ icon: Icon, children }: { icon: BtnIcon; children: React.ReactNode }) {
  return (
    <span className="inline-flex max-w-full min-w-0 items-center justify-center gap-2">
      <Icon size={16} className="shrink-0" />
      <span className="line-clamp-2 leading-tight">{children}</span>
    </span>
  );
}

/**
 * ══════════════════════════════════════════════════════════════════════
 * **أسماءُ مراحل المكتب — بصيغةِ من يقرؤها**
 * ══════════════════════════════════════════════════════════════════════
 *
 * **المفاتيحُ من المحرّك** (`ops_stages`) — واحدةٌ لثلاث شاشات، **ولا
 * جدولَ طيٍّ هنا.** والذي يخصّ هذه الشاشة هو النصُّ وحدَه.
 *
 * **وصيغةُ الزبون لا تصلح للمكتب**: عنده «في الطريق **إليك**» و«وصل
 * **إليك**» — **وموظّفُ المكتب ليس الزبون**، فيُقرأ الضميرُ خطأً على من
 * ليس صاحبَه.
 *
 * **وأسماءُ المكتب أشملُ عمدا** (قرارُ المالك ٢٠٢٦-٠٨-١٢: «الأسماء لازم
 * تكون أشمل، لأنّ المكتب يجب أن يعرف كلّ المراحل»): «قيد التجهيز **في
 * المتجر**» لا «قيد التجهيز» — **فمن قرأها عرف أين الطلبُ واقفٌ الآن
 * ومن يُسأل عنه.**
 */
const STAGE_LABELS: Record<string, string> = m.admin.ordersPage.stage;
/** **أسماءُ الحالات بلفظ المكتب** — لا «في الطريق إليك» (المشكلة ٢٣). */
const OFFICE_STATUS: Record<string, string> = m.admin.ordersPage.board.status;
const BOARD = m.admin.ordersPage.board;
/** **بعد كم دقيقة يصير عمرُ الطلب أصفر** — والأحمرُ من حكم المحرّك على المرحلة. */
const AGE_WARN_MIN = 30;
const REP_SHARE_T = m.admin.ordersPage.refundRepShare;
/** **نصوصُ سجلّ الطلبات** — قراراتُ المالك ٢٠٢٦-١٠-٠٤. */
const H = m.admin.ordersPage.history;

/**
 * **ما استُهلك في الوصول إلى هذه المرحلة** — منسّقاً، و`null` لا يُعرف.
 *
 * **والمرحلةُ الأولى بلا مدّة** — لا خطَّ فوقها يُقاس.
 */
function spanOf(
  times: (string | null)[] | undefined,
  i: number,
): string | null {
  const to = times?.[i];
  const from = i > 0 ? times?.[i - 1] : null;
  if (!to || !from) return null;
  return fmtSpan((Date.parse(to) - Date.parse(from)) / 1000);
}

/**
 * الأفعالُ الهدّامة — تُطلب لها ضغطةٌ ثانية على البطاقة.
 *
 * كلُّها تُنهي الطلب أو تعكس مالاً: الرفضُ والإلغاءُ يُرجعان ما دُفع، والفشلُ
 * يُغلق بلا تسليم، والاسترجاعُ يعكس تسويةً تمّت. **وما لا يُستدرَك لا يُترك
 * لضغطةٍ واحدة.**
 */
const DESTRUCTIVE = new Set(["rejected", "cancelled", "failed", "refunded"]);

/**
 * **من يتحمّل نصيبَ المندوب عند الاسترجاع** (قرارُ المالك ٢٠٢٦-١٠-١٦) — مرآةُ `orders.RepShare*`.
 * **والمنصّةُ أوّلاً لأنّها الافتراض.**
 */
const REP_SHARES = ["platform", "merchant", "driver"] as const;
type RepShare = (typeof REP_SHARES)[number];

/**
 * ══════════════════════════════════════════════════════════════════════
 * **وما انتهى قبل أن يصل لا فاتورةَ له**
 * ══════════════════════════════════════════════════════════════════════
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-١٢: «طبعاً الطلبُ الملغى ما فيه فاتورة».)
 *
 * **الفاتورةُ ورقةُ ما وقع** — بضاعةٌ خرجت ومالٌ قُبض. **وطلبٌ أُلغي أو
 * رُفض أو تعذّر لم يخرج منه شيء**، فورقتُه تُثبت ما لم يحدث.
 *
 * **والاسترجاعُ يبقى له فاتورة**: وقع التسليمُ فعلاً ثمّ رُدّ المال —
 * **والورقةُ حجّةٌ في خلافٍ لاحق** لا إعلانُ بيع.
 */
const NO_INVOICE = new Set(["rejected", "cancelled", "failed"]);

/**
 * **الحالاتُ المنتهية** — مرآةُ `terminal()` في المحرّك.
 *
 * تلزم هنا لأنّ في الصفحة **مُرشِّحَين يستطيعان التناقض**: قائمةُ الحالة
 * و«الجارية فقط». **واختيارُ «مُسلَّم» والمربّعُ مؤشَّرٌ يُخرج لا شيء** —
 * `AND (NOT $6 OR o.closed_at IS NULL)` — **ولا كلمةَ تقول لماذا.**
 *
 * وقع فعلاً (٢٠٢٦-٠٨-٠٣): بحث المالكُ عن طلبٍ مُسلَّمٍ ليسترجعه فلم يجد شيئاً.
 * **وقائمةٌ فارغةٌ تُقرأ «لا طلباتِ لديك» لا «مُرشِّحاك يتنازعان».**
 */
const CLOSED_STATUSES = new Set([
  "delivered",
  "rejected",
  "cancelled",
  "failed",
  "refunded",
]);

/**
 * **الحالاتُ التي يكون فيها لإثبات التسليم معنى.**
 *
 * الإثباتُ لا يوجد إلّا بعد أن يسلّم السائقُ أو يتعذّر عليه. **وسطرٌ فارغٌ في
 * طلبٍ لم يُقبل بعد يُسأل عنه ولا جواب** — «كيف والطلبُ لسّا ما وافقنا عليه
 * أساساً؟» (المالك ٢٠٢٦-٠٨-٠٤).
 */
/**
 * **إثباتُ التسليم — ولا يُعرض إلّا حيث يقع.**
 *
 * كان يظهر من «السائق وصل»: **صفٌّ فارغٌ يسأل عن صورةٍ لم تُلتقط بعد**، فيُقرأ
 * نقصاً ويُبحث عن سببه. **والفراغُ الذي لا يعني شيئاً يُعلّم العينَ أن تتخطّى
 * الصفَّ** — فلا تراه حين يعني.
 *
 * **ولا في الفشل**: طلبٌ لم يُسلَّم لا إثباتَ تسليمٍ له، **وسببُ التعذّر مكتوبٌ
 * في مكانه.**
 *
 * **ويبقى في المسترجَع**: الاسترجاعُ يقع بعد تسليمٍ وقع — **والصورةُ بيّنتُه
 * حين يُنازَع فيه.**
 *
 * (قرارُ المالك ٢٠٢٦-٠٨-٠٤: «إثباتُ التسليم يظهر فقط بحالة تمّ التسليم».)
 */
const PROOF_STATUSES = new Set(["delivered", "refunded"]);

/**
 * **الحالاتُ التي يكون فيها للسائق معنى.**
 *
 * الطلبُ لا يبلغ السائقَ إلّا بعد أن يُقبل ويُحوَّل ويُعلن جاهزاً — **فحقلُ
 * سائقٍ في طلبٍ «بانتظار التأكيد» يسأل عمّن لا وجودَ له بعد.**
 *
 * قرارُ المالك (٢٠٢٦-٠٨-٠٤): «إسنادُ السائق لا يظهر في هذه المرحلة أصلاً —
 * الطلبُ ما زال بالانتظار، كيف يكون اسمُ السائق موجوداً؟ وغيرُ احترافيٍّ
 * وجودُه بهذه المرحلة».
 *
 * **وهي القاعدةُ نفسُها التي أخفت إثباتَ التسليم**: حقلٌ يظهر فارغاً قبل أوانه
 * **يُتعلَّم تجاهلُه، ثمّ يمتلئ يوماً فلا يُنظر إليه.**
 */

// أزرار الانتقال المتاحة للعمليات/الأدمن حسب الحالة (مرآة لخارطة الخادم)
const OPS_NEXT: Record<string, string[]> = {
  // **وزرٌّ واحدٌ للإنهاء قبل القبول.**
  //
  // كان «رفض المتجر» و«إلغاء الطلب» جنباً إلى جنبٍ في طلبٍ لم يُقبل بعد —
  // **وأثرُهما عند الزبون واحد**: طلبٌ انتهى قبل أن يبدأ، ولا مالَ تحرّك، ولا
  // مخالفةَ تُحسب (المنهي هو العمليات لا المتجر). **وزرّان لفعلٍ واحدٍ يجعلان
  // من يضغط يتردّد ثمّ يختار عشوائياً.**
  //
  // **وبقي «الرفض» لا «الإلغاء»** — بقرار المالك (٢٠٢٦-٠٨-٠٤): «نخلّي رفض
  // المتجر، مشان إذا فعّلنا المتاجر لاحقاً: رفضُ المتجر لا يذهب للزبون مباشرةً
  // بل يعود للمنصة وتحوّله لمتجرٍ آخر». **فاللفظُ يحمل مستقبلَه.**
  //
  // **واسمُه اليومَ «رفض» مجرّداً**: «قبولٌ ورفض» زوجٌ يُقرأ بلا تفكير،
  // **و«رفض المتجر» تسأل عمّن رفض** — والرافضُ في وضعنا هو المنصة.
  //
  // **والإلغاءُ يبقى بعد القبول** — هناك يختلفان: أُعلن للزبون أنّ طلبَه قُبل،
  // فإنهاؤه إلغاءٌ لالتزامٍ لا ردٌّ لطلب.
  pending: ["accepted", "rejected"],
  // **ولا «بدء تحضير» في المنصة — ولا إلغاءَ بعد القبول.**
  //
  // # «بدء التحضير» لا وجودَ له
  //
  // **المطبخُ خارج النظام**: يُبلَّغ على واتساب ولا يضغط شيئاً. **فإعلانُ
  // «بدأ يحضّر» عنه ادّعاءُ ما لا نعلمه** — وقد يكون الطبّاخُ لم يفتح الرسالة.
  //
  // والفعلُ الحقيقيُّ اسمُه ما هو: **تحويلُ الطلب إلى المتجر**، أو إلى متجرٍ
  // آخر. **والمحرّكُ يسمح `accepted → dispatching` رأساً** — دون المرور بحالٍ
  // لا يعلمها أحد.
  //
  // # والإلغاءُ بعد القبول مايصير
  //
  // **قبلنا الطلبَ فالتزمنا.** ومتجرٌ لا يستطيع لا يُلغي الطلبَ بل يُحوَّل إلى
  // غيره — **والمنصةُ لم تُفتح لترفض طلبات.**
  //
  // **ويبقى الإلغاءُ لغيرها**: للزبون في نافذته، وللمتجر حين ينفد صنفُه —
  // **وهما يعلمان ما لا تعلمه.**
  //
  // (قرارُ المالك ٢٠٢٦-٠٨-٠٤ — وقد صُحّحت هذه البطاقةُ مرّاتٍ قبله: «ما في
  // شي بالمنصة اسمه بدء التحضير، خلص اسمه تحويل للمتجر أو تحويل لمتجر آخر.
  // وإلغاء الطلب ما يصير أساساً لأنّنا وافقنا على طلب — حتى لو ما في عندي
  // متجرٌ معيّن نجيب من متجرٍ ثانٍ. ونحن ما فتحنا المنصة مشان نرفض طلبات».)
  // **والإلغاءُ متاحٌ لحتّى الاستلام** (قرارُ المالك ٢٠٢٦-١٠-٢٥: «كل الطلبات أقدر ألغيها») — ينقض
  // «الإلغاءُ بعد القبول مايصير» (٢٠٢٦-٠٨-٠٤). والمحرّكُ يسمح به حتّى `at_pickup`، **وبسببٍ
  // إلزاميّ**؛ وبعد التحويل للمالك وحدَه (`opsNext` يحجبه عن الموظّف — P5).
  accepted: ["cancelled"],
  preparing: ["cancelled"], // + إسناد سائق
  dispatching: ["cancelled"], // + إسناد سائق
  assigned: ["at_pickup", "cancelled"],
  // ══════════════════════════════════════════════════════════════════
  // **و«فشل التوصيل» للمكتب بعد التسليم إلى السائق**
  // ══════════════════════════════════════════════════════════════════
  //
  // **(قِيس ٢٠٢٦-٠٩-٠٢: المحرّكُ يعطي المكتبَ حقَّ الإفشال من أربع
  // حالاتٍ — والشاشةُ تُخفيه في أربعتها.)**
  //
  // **والحاجةُ إليه واقعةٌ لا مفترضة** (بلاغُ المالك ٢٠٢٦-٠٩-٠٢):
  // **هاتفُ السائق يموت في منتصف الطريق فيقف الطلبُ معلّقاً**، ولا
  // يملك المكتبُ أن يُنهيه.
  //
  // # وليس هذا إلغاءً
  //
  // **والفرقُ ليس لفظاً**: الإلغاءُ يقول «رفضنا أن نخدم»، **والفشلُ
  // يقول «حاولنا فلم ننجح»** — سائقٌ انقطع، أو زبونٌ لا يردّ، أو
  // عنوانٌ لا يوجد.
  //
  // **وقرارُ المالك ٢٠٢٦-٠٨-٠٤ يمنع الأوّل** («وافقنا على طلب…
  // ونحن ما فتحنا المنصة مشان نرفض طلبات») **ولا يمسّ الثاني** —
  // فمن التزم بطلبٍ لم يلتزم بأن ينجح فيه مهما وقع.
  //
  // **والسببُ إلزاميٌّ** (`requiresReason` في المحرّك)، والشاشةُ
  // تفتح نافذتَه من نفسها لأنّ «failed» في `DESTRUCTIVE`.
  //
  // **و«تمّ التسليم» تبقى للسائق وحدَه** — من ادّعاها عن غيره
  // سجّل تسليماً لم يقع، **وذاك كذبٌ في دفتر.**
  // **وعند المتجر لا «فشل» من هنا** (٢٠٢٦-١٠-٠٣) — «حوّل لمتجرٍ آخر» من لوحة الطلب.
  at_pickup: ["picked_up", "cancelled"],
  // **وبعد الاستلام لا «فشل» من هنا أيضاً** (٢٠٢٦-١٠-٠٣): الإنهاءُ «عُد إلى المكتب»
  // بذنبٍ يكتبه المكتب من لوحة «الطلب مع السائق» — والمحرّكُ يردّ غيرَه.
  picked_up: ["on_the_way"],
  on_the_way: ["at_dropoff"],
  // **وعند الباب لا «فشل» من هنا** (قرارُ المالك مساءَ ٢٠٢٦-١٠-٠٢، البند ١):
  // المحرّكُ يردّ `door_needs_ops` على الانتقال العامّ — **والإنهاءُ من لوحة
  // «عند باب الزبون»** بذنبٍ يكتبه المكتب (`DoorPanel`).
  at_dropoff: ["delivered"],
  /* **ولا استرجاعَ بعد التسليم من هنا.**

     (قرارُ المالك ٢٠٢٦-٠٨-٠٩، وقد قاله قبلَها: «ما فائدة الاسترجاع بعد
      تسليم الطلب… لا داعي له أصلاً وذكرنا ذلك سابقاً».)

     **وردُّ المال بابُه الشكوى**: يشكو الزبونُ فتُقرأ شكواه وتُحلّ بتعويضٍ
     يُقيَّد باسمها (`support.Resolve`). **وزرٌّ في بطاقة الطلب بابٌ ثانٍ
     للشيء نفسِه — وأسوأُ**: بلا شكوى تُقرأ، ولا سببٍ يُكتب، ولا مهلةٍ تحكمه.

     **والحالةُ تبقى معرَّفةً** لطلباتٍ قديمةٍ حملتها — يُقرأ تاريخُها ولا
     يُصنع منها جديد. */
  delivered: [],
};

/**
 * **وخارطةُ الطلب الخاصّ — بلا «مقبول» ولا «تحضير».**
 *
 * (تصحيحُ المالك ٢٠٢٦-٠٨-٠٩: «لا يوجد تحويل للمتجر، هذا خطأ — لأنّه بالأساس
 *  الطلبُ ليس من متجر».)
 *
 * **«مقبول» تعني قَبِله المتجر** — ولا متجرَ هنا. **فكانت الإدارةُ تضغط
 * مرّتين**: تقبل نيابةً عن لا أحد، ثمّ تحوّل.
 *
 * **ومرآةُ `customTransitions` في المحرّك** — والمحرّكُ يحكم، وهذه تعرض.
 */
const CUSTOM_NEXT: Record<string, string[]> = {
  pending: ["dispatching", "rejected"],
  // **وإلغاءٌ من الإدارة ما لم يُشترَ بعد** (المالك ٢٠٢٦-١٠-٢٥: «نقدر نلغي الطلب في حال ما اتّفقنا
  // مع الزبون… ويقدر يطلب طلب جديد») — مرآةُ `customTransitions` في المحرّك، **وبسببٍ إلزاميّ**
  // (`cancelled` في `DESTRUCTIVE`). وبعد «اشتريت» لا إلغاء: البضاعةُ بمال السائق.
  dispatching: ["cancelled"],
  assigned: ["cancelled"],
};

/**
 * **و«لدي توصيلة» تمرّ بالمكتب كأيّ طلب** (قرارُ المالك ٢٠٢٦-١٠-٠٥).
 *
 * **قبولٌ أو رفضٌ في الوضعين** — المتجرُ هو من طلبها فلا يقبلها من نفسِه،
 * **ولا «تحويلَ للمتجر»**: بعد القبول تنزل الطابورَ بنفسها، **وإن لم تنزل
 * (`orders.auto_dispatch` مطفأ) فزرُّ «إلى السائقين» هنا.**
 *
 * **ومرآةُ `merchantDeliveryHead` في المحرّك** — والمحرّكُ يحكم، وهذه تعرض.
 */
const MERCHANT_DELIVERY_NEXT: Record<string, string[]> = {
  pending: ["accepted", "rejected"],
  accepted: ["dispatching", "cancelled"],
};

/** مراحلُ الطريق — لا يملكها إلّا من يسير فيها (مرآةُ `driverOnly`). */
/**
 * **ولا تدخّلَ يدويٌّ في مراحل الطريق — لا في شيءٍ منها.**
 *
 * كان زرٌّ يُعلن «وصل المتجر» و«تمّ الاستلام» بتوقيع المالك. **والتوقيعُ
 * يُصدّق السجلَّ ولا يُصدّق الواقع.**
 *
 * **وقولُها من مكتبٍ ادّعاءُ ما لا يُعلَم**: من يجلس خلف مكتبه لا يعرف أين
 * المتجرُ ولا تحرّك من مكانه — **فكيف يقول إنّ السائقَ استلم؟** (قرارُ المالك
 * ٢٠٢٦-٠٨-٠٤ بلفظه.)
 *
 * # وماذا لو تعطّل هاتفُ السائق؟
 *
 * **يُحرَّر الطلبُ لا تُعلَن مرحلتُه**: `→ dispatching` يُفرّغ الإسنادَ ويعيده
 * إلى الطابور، **فيأخذه سائقٌ آخرُ ويقول هو ما جرى.**
 *
 * **والتحريرُ تخلٍّ عن إسنادٍ لم يُثمر، والإعلانُ شهادةٌ على واقعة** — والأوّلُ
 * لا يقيّد قرشاً والثاني يحرّك المالَ كلَّه.
 */

/** الحالاتُ التي يجوز فيها التحويل — **قبل خروج البضاعة**. */
/**
 * **الحالاتُ التي يجوز فيها التحويل** — **قبل خروج البضاعة.**
 *
 * # ولا يُعرض في وضع «المنصة تدير»
 *
 * قرارُ المالك (٢٠٢٦-٠٨-٠٤): «احذف التحويل لمتجرٍ آخر، نمشي حركةً حركة» —
 * ثمّ في النفَس نفسِه: «نُبقي رفضَ المتجر، **مشان إذا فعّلنا المتاجر لاحقاً:
 * رفضُ المتجر لا يذهب للزبون مباشرةً بل يعود للمنصة وتحوّله لمتجرٍ آخر**».
 *
 * **فالتحويلُ ليس زائداً — هو سابقٌ لأوانه.** ومعناه يولد حين يملك المتجرُ
 * أن يرفض: عندها يعود الطلبُ إلى المنصة **ولها أن تُنقذه بمتجرٍ ثانٍ بدل أن
 * تعتذر للزبون.** وفي وضعنا اليوم لا رفضَ من متجرٍ أصلاً، **فالزرُّ يعرض
 * علاجاً لمرضٍ لا وجودَ له.**
 *
 * **ولم تُحذف شيفرتُه** — تُحذف الميزةُ فتُعاد كتابتُها من الذاكرة ناقصة.
 *
 * # ولا قبل القبول
 *
 * `pending` نُزعت: **التحويلُ يقبل الطلبَ ضمناً** (يردّ المسارُ `accepted`)،
 * **فضغطةٌ عليه تقبل نيابةً عن المالك بلا أن يقول قبلت** وتبدأ مهلةُ إلغاء
 * الزبون. والحارسُ في المحرّك أيضاً لا في الشاشة وحدَها.
 */
const TRANSFERABLE = new Set([
  "accepted",
  "preparing",
  "dispatching",
  "assigned",
  "at_pickup",
]);

const DRIVER_ONLY = new Set([
  "at_pickup",
  "picked_up",
  "on_the_way",
  "at_dropoff",
  "delivered",
  // **و«فشل التوصيل» خرجت من هنا** ٢٠٢٦-٠٩-٠٢ — انظر `OPS_NEXT`.
  // **وكانت تُخفيه عن المكتب في الحالات الأربع التي يسمح بها
  // المحرّك**، فيبقى طلبٌ انقطع سائقُه معلّقاً بلا مُنهٍ.
]);

/** ما بلغه الطلبُ بعد تحويله إلى المتجر (مرآةُ `afterHandoff`). */
const AFTER_HANDOFF = new Set([
  "dispatching",
  "assigned",
  "at_pickup",
  "picked_up",
  "on_the_way",
  "at_dropoff",
]);

/**
 * ما تملكه العملياتُ فعلاً — **مرآةُ `orders/modes.go`**.
 *
 * # القاعدةُ الحاكمة
 *
 * **بعد التحويل إلى المتجر: المنصةُ عينٌ لا يد.** قامت بدورها — قبلت وحوّلت —
 * وانتهى عملُها. وما بعدها يقع في مطبخٍ لا تراه وعلى طريقٍ لا تسلكه.
 *
 * # والخادمُ هو الحَكَم
 *
 * هذه الدالة **تُخفي ما سيُردّ** فلا يضغط الموظّفُ زرّاً يعتذر. ولو انحرفت عن
 * الخادم لظهر زرٌّ لا يعمل — **وهو أخفُّ ضرراً من زرٍّ يعمل ولا يجب أن يعمل**.
 *
 * # والأدمن فوقها
 *
 * المالكُ يبقى قادراً وكلُّ فعلٍ له مُسجَّل. **ونظامٌ بلا تجاوزٍ في أيّ موضع
 * يُصلَح بجراحةٍ في قاعدة البيانات حين يقع ما لم يُحسب.**
 */
function opsNext(
  status: string,
  selfManage: boolean,
  hasDriver: boolean,
  isAdmin: boolean,
  kind?: string,
): string[] {
  // **والطلبُ الخاصُّ خارطتُه أقصر** — (تصحيحُ المالك ٢٠٢٦-٠٨-٠٩): موافقةٌ
  // واحدةٌ تُنزله الطابور. **ولا «مقبول» ولا «تحضير»** — لا متجرَ يقبل ولا
  // مطبخَ يحضّر.
  // **وحارسُ «بعد التحويل لا إلغاءَ للموظّف» يسري على كلّ الأنواع** (تدقيقُ الطلبات ٢٠٢٦-١٠-٢٧) —
  // كانت الخارطتان تُرجَعان قبله، فيرى الموظّفُ «إلغاء» في الخاصّ والسيرفرُ يردّه (`modes.go`، P5).
  // **والمحرّكُ يطبّقه في وضع «المنصّة تدير» وحدَه.**
  const handoffGuard = (list: string[]) =>
    !isAdmin && !selfManage && AFTER_HANDOFF.has(status) ? list.filter((t) => t !== "cancelled") : list;
  if (kind === "custom") return handoffGuard(CUSTOM_NEXT[status] ?? []);
  if (kind === "merchant_delivery" && MERCHANT_DELIVERY_NEXT[status]) {
    return handoffGuard(MERCHANT_DELIVERY_NEXT[status]);
  }

  let next = OPS_NEXT[status] ?? [];

  // **ولا تُعلن العملياتُ ولا المالكُ بدءَ تحضيرٍ لم يبدأه أحدٌ منهما.**
  //
  // **قبل استثناء الأدمن لا بعده**: كان الاستثناءُ يسبق كلَّ حارس، **فسقط
  // أهمُّها عمّن أحدث المشكلة** — وشكوى المالك قالت «ضُغطت بيد الأدمن».
  //
  // **وهي مسألةُ معرفةٍ لا صلاحية**: كونُك المالكَ لا يمنحك عِلماً بما يجري في
  // مطبخِ غيرك. والمحرّكُ يفرضها أيضاً (`modes.go`) — **والشاشةُ تُخفي ما
  // يرفضه الخادم، فلا زرَّ يَعِد بما يُعتذر عنه.**
  if (!selfManage) next = next.filter((t) => t !== "preparing");

  // **ومراحلُ الطريق مقروءةٌ للمنصة لا ملموسة** — نصُّ قرار المالك. ولا
  // استثناءَ له: **لا هو ولا موظّفُه يعلم أنّ السائقَ وصل أو استلم.**
  next = next.filter((t) => !DRIVER_ONLY.has(t));

  // **وما بقي فسلطةٌ يملكها المالك** — تدخّلٌ مسجَّلٌ في سجلّ التدقيق:
  // القبولُ نيابةً عن متجرٍ لا يستجيب، والإلغاءُ بعد التحويل.
  if (isAdmin) return next;

  // **المتجر يدير**: القبولُ والرفضُ اختصاصُه.
  if (selfManage && status === "pending") {
    next = next.filter((t) => t !== "accepted" && t !== "rejected");
  }

  // **ولا تُعلن العملياتُ بدءَ تحضيرٍ لم تبدأه** — التحضيرُ فعلٌ في مطبخٍ
  // خارج النظام. وقد وقعت فعلاً في تجربةٍ حيّة: ضُغطت بعد ثانيةٍ من القبول
  // **والمتجرُ لم يُبلَّغ بعد**.
  next = next.filter((t) => t !== "preparing");

  // **وبعد التحويل لا تُلغي طلباً** — ولو لم يمسكه سائقٌ بعد. وما قبله بيدها:
  // طلبٌ لم يعلم به مطبخٌ ولا تحرّك له سائق.
  // **وفي «المنصّة تدير» وحدَها** (قرارُ المالك ٢٠٢٦-١٠-٢٧) — المحرّكُ لا يحجبه في «المتاجر تدير»
  // (`rolesUnderMode` يرجع قبل حارس `afterHandoff`)، فكان الزرُّ غائباً والخادمُ يقبله.
  if (!selfManage && AFTER_HANDOFF.has(status)) {
    next = next.filter((t) => t !== "cancelled");
  }
  return next;
}

/**
 * **أتظهر لوحةُ «الطلب مع السائق»؟** — عند الباب دائماً، وقبله ببلاغٍ أو أمر.
 *
 * **ودالّةٌ واحدةٌ للوحة ولزرّ البطاقة**: حين تظهر عند المتجر يكون «حوّل لمتجر
 * آخر» فيها، **فلا يُعرض زرّان بالاسم نفسِه** (المشكلة ٤).
 */
/**
 * **حالاتُ «البضاعةُ مع السائق والطلبُ قائم»** — مرآةُ `orders.AfterPickup` في المحرّك، وفيها وحدَها
 * يقبل `door-resolution` العودةَ بالبضاعة.
 */
const AFTER_PICKUP_LIVE = new Set(["picked_up", "on_the_way", "at_dropoff"]);

function doorVisible(o: OrderRow): boolean {
  return (
    o.status === "at_dropoff" ||
    ((o.status === "assigned" ||
      o.status === "at_pickup" ||
      o.status === "picked_up" ||
      o.status === "on_the_way") &&
      !!(o.door?.report_code || o.door?.instruction))
  );
}

function translateKey(key: string): string {
  let node: unknown = m;
  for (const part of key.split(".")) {
    if (typeof node !== "object" || node === null) return m.errors.internal;
    node = (node as Record<string, unknown>)[part];
  }
  return typeof node === "string" ? node : m.errors.internal;
}

// ---------- الشاشة الرئيسية ----------

export default function OrdersScreen({ mode }: { mode: "live" | "history" }) {
  /**
   * **إعدادا التسليم ويومُ الحساب من `GET /orders/board`** (تدقيقُ ٢٠٢٦-١٠-٢٧) — كانا من `/settings`
   * فيُردّ ٤٠٣ لمن لا يملك قراءتها، **وكان «اليوم» يبدأ نصفَ الليل والخادمُ يبدؤه بساعة الفتح.**
   */
  const [delivery, setDelivery] = useState({ photo: false, code: false });
  const [serverToday, setServerToday] = useState("");
  const params = useSearchParams();
  const initialQ = params.get("q") ?? "";
  const [data, setData] = useState<OrderPage | null>(null);
  /** آخرُ أعدادٍ وصلت — **تُعرض ريثما تصل الجديدة.** */
  const lastCounts = useRef<Record<string, number> | undefined>(undefined);
  // **والحالُ من الرابط** — بطاقاتُ «بانتظار قرارك» في الرئيسيّة تفتح الشاشةَ
  // مرشَّحة (قرارُ المالك ٢٠٢٦-١٠-٠٣).
  const [status, setStatus] = useState(params.get("status") ?? "");
  /** **بلاغُ سائقٍ ينتظر قرارَ المكتب** — شرطُ العدّ في الرئيسيّة نفسُه. */
  const [awaiting, setAwaiting] = useState(params.get("awaiting") === "1");
  /** **مرحلةُ الجاري** — بطاقاتُ «الآن» في رئيسيّة المدير (٢٠٢٦-١٠-٠٤). */
  const [stage, setStage] = useState(params.get("stage") ?? "");
  /**
   * **فلترُ اللوحة** — عدّادٌ ضُغط (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٣). **وشرطُه في
   * الخادم نفسُه الذي عدّه** (`orders.BoardFilterSQL`) — فالرقمُ يطابق القائمة.
   */
  const [board, setBoard] = useState(params.get("filter") ?? "");
  /**
   * **طلبٌ بعينه** (`?id=`) — من خريطة العمليّات والإشعار والتنبيه (المشكلة ٢١).
   * يُجلب ويُبحث برقمه ويُعلَّم في بطاقته.
   */
  const [focusId, setFocusId] = useState(params.get("id") ?? "");
  const [focusMissing, setFocusMissing] = useState(false);
  const [query, setQuery] = useState(initialQ);
  /**
   * **شاشتان لا شاشةٌ بمربّع.**
   *
   * كانت الجاريةُ والمنتهيةُ في قائمةٍ واحدةٍ يفصلهما مربّعُ اختيار، **ومربّعٌ
   * افتراضيٌّ ينازع قائمةَ الحالة**: من اختار «مُسلَّم» خرجت قائمتُه فارغةً
   * ولا كلمةَ تقول لماذا.
   *
   * وأعمقُ من ذلك: **هما سؤالان مختلفان.** «ما الذي يحتاجني الآن؟» شاشةُ عمل
   * تُفتح كلَّ دقيقة، **و«ماذا جرى لهذا الطلب؟» شاشةُ بحثٍ تُفتح عند شكوى.**
   * وخلطُهما يجعل الأولى تُقرأ سجلّاً والثانية تُقرأ عملاً.
   *
   * قرارُ المالك (٢٠٢٦-٠٨-٠٣): «يجب أن نفصل بين الطلبات الجديدة والسابقة —
   * شاشةُ طلباتٍ فقط للجديدة، وقسمٌ للطلبات بعد التعامل معها لمتابعة حالتها
   * وإذا حصل خطأٌ أو شكوى».
   *
   * **والبحثُ بالرقم يعبر الشاشتين**: من كتب رقماً يريد ذلك الطلبَ بعينه
   * **حيثما كان** — فلا يُحبَس في نصف القائمة.
   */
  const searching = query.trim() !== "";
  const live = mode === "live";
  const [page, setPage] = useState(() => Math.max(1, Number(params.get("page")) || 1));
  // ══════════════════════════════════════════════════════════════════
  // **مُرشِّحاتُ السجلّ — بالتاريخ والمتجر والسائق** (قرارُ المالك ٢٠٢٦-١٠-٠٣)
  // ══════════════════════════════════════════════════════════════════
  //
  // **وكلُّها في الرابط** — تُقرأ عند الفتح وتُكتب عند التغيير، **فرابطٌ
  // يُرسَل إلى زميلٍ يفتح عليه ما رآه صاحبُه بعينه.** واليومُ يومُ دمشق.
  const [from, setFrom] = useState(params.get("from") ?? "");
  const [to, setTo] = useState(params.get("to") ?? "");
  const [merchantId, setMerchantId] = useState(params.get("merchant") ?? "");
  const [driverId, setDriverId] = useState(params.get("driver") ?? "");
  // **وبرقمه** («القصور #M-1045») — متجران باسمٍ واحدٍ في المرشِّح لا يختلطان.
  const [storeList, setStoreList] = useState<{ id: string; name: string; number: number }[]>([]);
  const [driverList, setDriverList] = useState<DriverRow[]>([]);
  /**
   * **حالُ قائمتَي المرشِّح** — كان فشلُهما أو غيابُ الصلاحية يُخفي المرشِّحَ صامتاً
   * (سجلُّ الطلبات، المشكلة ١٩). **فيُقال لماذا غاب.**
   */
  const [storesState, setStoresState] = useState<"ok" | "failed" | "denied">("ok");
  const [driversState, setDriversState] = useState<"ok" | "failed" | "denied">("ok");
  /** **نوعُ الطلب** — عاديٌّ أو خاصٌّ أو توصيلة (سجلُّ الطلبات ٢٠٢٦-١٠-٠٤). */
  const [kind, setKind] = useState(params.get("kind") ?? "");
  /** **طريقةُ الدفع والمتأخّرُ والعمولةُ الممحيّة** — فلاترُ السجلّ (ملفُّ الطلب ٢٠٢٦-١٠-٣٠). */
  const [pay, setPay] = useState(params.get("pay") ?? "");
  const [lateOnly, setLateOnly] = useState(params.get("late") === "1");
  const [waivedOnly, setWaivedOnly] = useState(params.get("waived") === "1");
  /** **الطلبُ المفتوحُ في اللوحة الجانبيّة** — `?order=` رابطٌ يُرسَل لزميل (البند ٤). */
  const [panelId, setPanelId] = useState(params.get("order") ?? "");
  /** **ما زال يُحمَّل** — كلُّ تغيير فلترٍ يقول ذلك (المشكلة ١٧). */
  const [loading, setLoading] = useState(true);
  /**
   * **في طلباتٍ جديدة** — السجلُّ لا يتحدّث وحدَه (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٦):
   * يُقرأ ولا يُعمَل عليه، **وقائمةٌ تتحرّك تحت عين من يقرأ تُضيّعه.** فيُقال إنّ
   * شيئاً تغيّر ويُحدَّث بضغطة.
   */
  const [stale, setStale] = useState(false);
  const [exportErr, setExportErr] = useState("");
  const [exporting, setExporting] = useState(false);
  const router = useRouter();
  const pathname = usePathname();
  const [error, setError] = useState("");
  const [alerts, setAlerts] = useState<Alert[]>([]);
  /**
   * أيُدير المتجرُ طلباته بنفسه؟
   *
   * **`null` تعني «لم نعرف بعد»** لا «المنصة تدير»: لو بدأناها `false` لظهر
   * زرُّ الإرسال لحظةً في كل بطاقة ثم اختفى — **ووميضُ زرٍّ كاذب يُفقد الثقة
   * بكل زرّ**.
   */
  const [selfManage, setSelfManage] = useState<boolean | null>(null);
  /** مهلةُ ظهور زرّ الإسناد اليدويّ — من الإعدادات لا من الشيفرة */
  const [assignAfterMin, setAssignAfterMin] = useState(10);
  /** **مدّةُ منع النقد بذنب الزبون** — من الإعدادات، تُقال قبل «عُد إلى المكتب». */
  const [cashBanDays, setCashBanDays] = useState(30);
  /**
   * **طلبٌ أُعيد إلى المكتب من لوحة الباب** — يخرج من شاشة العمل، **فالتذكيرُ
   * بتسوية بضاعته يُقال هنا لا في بطاقته.**
   */
  const [returnedNumber, setReturnedNumber] = useState<number | null>(null);
  /**
   * **كم سائقاً في الدوام الآن** — يُقرأ قبل التحويل لا بعده.
   *
   * التحويلُ يُبلّغ المطعمَ فيبدأ الطبخ، **ثمّ ينزل الطلبُ إلى من يحمله.**
   * فإن لم يكن أحدٌ في الدوام **طُبخ طعامٌ لا حاملَ له** — ويبرد بينما تنتظر
   * العملياتُ سائقاً لا يأتي. **و`null` مجهولٌ لا صفر**: تعذُّرُ القراءة لا
   * يوقف العمل بإنذارٍ كاذب.
   */
  const [onShift, setOnShift] = useState<number | null>(null);
  // **الأدمن فوق قاعدة «عينٌ لا يد»** — تجاوزُ المالك، وكلُّ فعلٍ له مُسجَّل.
  const { user: me, can } = useAuth();
  const isAdmin = !!me?.roles.includes("admin");
  // **«إنهاء الطلب» من لحظة الاستلام** (قرارُ المالك ٢٠٢٦-١١-٠٣: «الإدارة تتحكم بكلشي لحتى ما يكتمل الطلب») —
  // يفتح لوحةَ «الطلب مع السائق» بالطريق ولو ما بلّغ السائق.
  const [ending, setEnding] = useState<Set<string>>(() => new Set());

  // ══════════════════════════════════════════════════════════════════
  // **عدّاداتُ اللوحة وإعداداتُها من بابٍ واحد** (`GET /orders/board`)
  // ══════════════════════════════════════════════════════════════════
  //
  // **كانت الشاشةُ تقرأ `/settings`** — ودورٌ مخصّصٌ بلا `settings.read` يأخذ
  // افتراضاتٍ مكتوبةً هنا (مهلةَ ١٠ و«المنصّة تدير») **قد تخالف إعداداتِ المالك**
  // (المشكلة ٣٢). **والآن يرسلها الخادمُ مع العدّادات** لمن يقرأ الطلبات.
  const [counts0, setCounts0] = useState<Record<string, number> | null>(null);
  /** **ونبضةُ «الموقع المباشر اليوم»** — تزيد مع كلّ قراءةٍ للّوحة فيُعاد سطرُه. */
  const [liveStatsTick, setLiveStatsTick] = useState(0);
  /** **حدُّ توقّف موضع السائق** — من المحرّك لا رقمٌ هنا. */
  const [staleMin, setStaleMin] = useState(15);
  const [countsFailed, setCountsFailed] = useState(false);
  const loadBoard = useCallback(async () => {
    try {
      const r = await api<{ counts: Record<string, number>; meta: BoardMeta }>(
        "/api/v1/admin/orders/board",
      );
      setCounts0(r.counts);
      setLiveStatsTick((n) => n + 1);
      setCountsFailed(false);
      setAssignAfterMin(r.meta.manual_assign_after_min);
      setCashBanDays(r.meta.cash_ban_days);
      setStaleMin(r.meta.stale_location_minutes);
      setSelfManage(r.meta.orders_mode === "merchants");
      setDelivery({ photo: !!r.meta.require_delivery_photo, code: !!r.meta.delivery_code_required });
      if (r.meta.today) setServerToday(r.meta.today);
    } catch {
      setCountsFailed(true);
      setSelfManage((v) => (v === null ? false : v));
    }
  }, []);
  useEffect(() => {
    void loadBoard();
  }, [loadBoard]);

  /**
   * **الطلباتُ الجديدةُ التي لم يُضغط عليها «استلمتها»** — وهي ما يرنّ (البند ٥).
   *
   * **من فلتر الخادم `new`** — لا من الصفحة المعروضة: طلبٌ جديدٌ في الصفحة
   * الثانية أو خارج فلترٍ مفتوحٍ يرنّ أيضاً.
   */
  const [newOrders, setNewOrders] = useState<NewOrder[]>([]);
  /** **العددُ الحقيقيُّ للجديدة** — من `total` لا من طول الصفحة (أكثرُها ٢٠). */
  const [newTotal, setNewTotal] = useState(0);
  const loadNew = useCallback(async () => {
    if (!live) return;
    try {
      const r = await api<OrderPage>(
        "/api/v1/admin/orders?open=1&filter=new&sort=priority&per_page=20",
      );
      setNewOrders(
        r.orders.map((o) => ({
          id: o.id,
          number: o.number,
          merchant_name: o.merchant_name,
          created_at: o.created_at,
        })),
      );
      setNewTotal(r.total ?? r.orders.length);
    } catch {
      // **ولا يُسكت الرنينُ لأنّ الجلبَ تعثّر** — تبقى القائمةُ كما كانت.
    }
  }, [live]);
  useEffect(() => {
    void loadNew();
  }, [loadNew]);

  /** **مدىً مقلوب** — «من» بعد «إلى» (المشكلة ١٣). لا يُجلب ويُقال لماذا. */
  const inverted = !live && from !== "" && to !== "" && from > to;

  const load = useCallback(async () => {
    if (inverted) {
      setLoading(false);
      return;
    }
    setLoading(true);
    try {
      const params = new URLSearchParams({
        status,
        query,
        // **والبحثُ يعبر الشاشتين** — من كتب رقماً يريده حيثما كان.
        open: live && !searching ? "1" : "",
        closed: !live && !searching ? "1" : "",
        awaiting: awaiting ? "1" : "",
        stage: live ? stage : "",
        filter: live ? board : "",
        // **والأولويّةُ لشاشة العمل** — المُنذَرُ أوّلاً ثمّ المتأخّرُ ثمّ الأقدم
        // (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ١). **والسجلُّ يبقى الأحدثَ أوّلاً.**
        sort: live ? "priority" : "",
        from: live ? "" : from,
        to: live ? "" : to,
        merchant_id: live ? "" : merchantId,
        driver_id: live ? "" : driverId,
        // **ونوعُ الطلب** (المشكلة ٢٠) **والأعدادُ تتبع البحثَ والفلاتر** (المشكلة ٨).
        kind: live ? "" : kind,
        pay: live ? "" : pay,
        late: !live && lateOnly ? "1" : "",
        waived: !live && waivedOnly ? "1" : "",
        counts: live ? "" : "1",
        page: String(page),
        // **وخمسةٌ وعشرون في السجلّ** (قرارُ المالك ٢٠٢٦-١٠-٠٣) — يُقرأ ولا
        // يُعمَل عليه، **وصفحاتٌ أقلُّ أخفُّ على من يبحث.**
        // **وخمسون في شاشة العمل** (البند ٢) — فلا ينزل طلبٌ عالقٌ إلى الصفحة الثانية.
        per_page: live ? "50" : "25",
      });
      setData(await api<OrderPage>(`/api/v1/admin/orders?${params}`));
      setError("");
      setStale(false);
    } catch (err) {
      setError(errorText(err));
    }
    setLoading(false);
    // **والسجلُّ لا يحتاج عدّادَ الوردية** (البند ٦) — كان يجلب السائقين كلَّهم مع كلّ حركة.
    if (!live) return;
    // **ويُقرأ مع كلّ تحديث** — سائقٌ يفتح دوامَه أو يُغلقه لا يُنتظر تحديثُ صفحة.
    // **وعدّادُ الوردية لمن يقرأ سجلَّ السائقين** — **والماليّةُ لا
    // تقرؤه، فكان النداءُ يُردّ ٤٠٣ في كلّ فتحةِ شاشة.** (قِيس.)
    if (!can("drivers.read")) {
      setOnShift(null);
      return;
    }
    try {
      const res = await api<
        { drivers: DriverRow[]; stale_location_minutes?: number } | DriverRow[]
      >(
        "/api/v1/admin/drivers",
      );
      const list = Array.isArray(res) ? res : res.drivers;
      setOnShift(
        list.filter((x) => x.on_shift && x.status === "active").length,
      );
    } catch {
      setOnShift(null);
    }
  }, [status, awaiting, stage, board, query, live, searching, page, from, to, merchantId, driverId, kind, pay, lateOnly, waivedOnly, inverted]);

  // **والرابطُ يتبع الشاشة** — `replace` لا `push`: كلُّ حرفٍ في البحث لا
  // يصير صفحةً في سجلّ المتصفّح يُرجَع إليها.
  useEffect(() => {
    const qs = new URLSearchParams();
    const put = (k: string, v: string) => {
      if (v) qs.set(k, v);
    };
    put("q", query);
    put("status", status);
    if (awaiting) qs.set("awaiting", "1");
    if (live) {
      put("stage", stage);
      put("filter", board);
      put("id", focusId);
    }
    if (!live) {
      put("from", from);
      put("to", to);
      put("merchant", merchantId);
      put("driver", driverId);
      put("kind", kind);
      put("pay", pay);
      if (lateOnly) qs.set("late", "1");
      if (waivedOnly) qs.set("waived", "1");
      put("order", panelId);
    }
    if (page > 1) qs.set("page", String(page));
    const next = qs.toString();
    router.replace(next ? `${pathname}?${next}` : pathname, { scroll: false });
  }, [router, pathname, live, query, status, awaiting, stage, board, focusId, from, to, merchantId, driverId, kind, pay, lateOnly, waivedOnly, panelId, page]);

  // ══════════════════════════════════════════════════════════════════
  // **وقائمتا المتجر والسائق — كاملتين، لمن يملك قراءتهما**
  // ══════════════════════════════════════════════════════════════════
  //
  // (سجلُّ الطلبات ٢٠٢٦-١٠-٠٤، المشكلة ١.) **كانت الشاشةُ تنتظر قائمةً والمحرّكُ
  // يردّ غلافاً `{merchants:[…]}`** فتبقى فارغةً ويختفي المرشِّح — **وأوّلَ عشرين
  // متجراً وحدَها** ولو قُرئ. **فتُقرأ الصفحاتُ كلُّها بالغلاف.** وتُجلب مرّةً عند
  // الفتح لا مع كلّ حركة (البند ٦).
  useEffect(() => {
    if (live) return;
    if (!can("merchants.read")) {
      setStoresState("denied");
    } else {
      void (async () => {
        try {
          const all: { id: string; name: string; number: number }[] = [];
          for (let p = 1; p <= 50; p++) {
            const r = await api<{ merchants: { id: string; name: string; number: number }[]; total: number }>(
              `/api/v1/admin/merchants?per_page=100&page=${p}`,
            );
            const got = r.merchants ?? [];
            all.push(...got);
            if (all.length >= r.total || got.length === 0) break;
          }
          setStoreList(all);
          setStoresState("ok");
        } catch {
          setStoresState("failed");
        }
      })();
    }
    if (!can("drivers.read")) {
      setDriversState("denied");
    } else {
      api<{ drivers: DriverRow[] } | DriverRow[]>("/api/v1/admin/drivers")
        .then((r) => {
          setDriverList(Array.isArray(r) ? r : r.drivers);
          setDriversState("ok");
        })
        .catch(() => setDriversState("failed"));
    }
  }, [live, can]);

  /**
   * **مدىً جاهز — بيوم الحساب لا بنصف الليل** (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧). «اليوم» من الخادم
   * (`account_day(now())`): يبدأ بساعة فتح الدوام كما يفلتر هو (`account_day_start`) — فالساعة ٢ بالليل
   * «اليوم» هو يومُ الأمس بالتقويم. **وتعذّرُه يُرجع إلى يوم دمشق.**
   */
  const today = serverToday || damascusDay();
  const presets: { id: string; label: string; from: string; to: string }[] = [
    { id: "today", label: m.admin.ordersPage.range.today, from: today, to: today },
    {
      id: "yesterday",
      label: m.admin.ordersPage.range.yesterday,
      from: shiftDay(today, -1),
      to: shiftDay(today, -1),
    },
    { id: "last7", label: m.admin.ordersPage.range.last7, from: shiftDay(today, -6), to: today },
    { id: "month", label: m.admin.ordersPage.range.month, from: `${today.slice(0, 8)}01`, to: today },
  ];
  const activePreset = presets.find((p) => p.from === from && p.to === to)?.id ?? "";
  /** **«تاريخ مخصّص» يفتح الخانتين** — ومدىً لا يطابق زرّاً يفتحهما من نفسه. */
  const [customRange, setCustomRange] = useState(false);
  const showDates = customRange || ((from !== "" || to !== "") && activePreset === "");
  const filtered =
    from !== "" || to !== "" || merchantId !== "" || driverId !== "" || kind !== "" || pay !== "" || lateOnly || waivedOnly;
  /** **امسح الفلاترَ كلَّها** — والبحثَ والحال (المشكلة ١٨). */
  const clearAll = () => {
    setFrom("");
    setTo("");
    setMerchantId("");
    setDriverId("");
    setKind("");
    setPay("");
    setLateOnly(false);
    setWaivedOnly(false);
    setStatus("");
    setQuery("");
    setPage(1);
  };

  /**
   * **تصديرُ هذه القائمة** — بالفلاتر الظاهرة نفسِها (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٢).
   * **فالرقمُ في الشاشة هو الرقمُ في الملف.** للمالك والماليّة (`finance.export`).
   */
  async function exportList() {
    setExporting(true);
    setExportErr("");
    try {
      const qs = new URLSearchParams();
      const put = (k: string, v: string) => {
        if (v) qs.set(k, v);
      };
      put("status", status);
      put("query", query);
      if (!searching) qs.set("closed", "1");
      put("from", from);
      put("to", to);
      put("merchant_id", merchantId);
      put("driver_id", driverId);
      put("kind", kind);
      put("pay", pay);
      if (lateOnly) qs.set("late", "1");
      if (waivedOnly) qs.set("waived", "1");
      const res = await apiFile(`/api/v1/admin/orders/export?${qs}`);
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `orders-${from || "all"}_${to || today}.csv`;
      a.click();
      URL.revokeObjectURL(url);
    } catch (err) {
      setExportErr(errorText(err));
    }
    setExporting(false);
  }

  useEffect(() => {
    const t = setTimeout(load, 250);
    return () => clearTimeout(t);
  }, [load]);

  // ══════════════════════════════════════════════════════════════════
  // **التنبيهاتُ — وفشلُها يُقال** (المشكلة ٣١)
  // ══════════════════════════════════════════════════════════════════
  //
  // **كان فشلُ الجلب يُخفي الشريطَ كأنّ شيئاً لم يعلق.**
  const [alertsFailed, setAlertsFailed] = useState(false);
  const loadAlerts = useCallback(async () => {
    // **ولا تنبيهاتِ تصعيدٍ في السجلّ** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٦).
    if (!live) return;
    try {
      setAlerts(await api<Alert[]>("/api/v1/admin/orders/alerts"));
      setAlertsFailed(false);
    } catch {
      setAlertsFailed(true);
    }
  }, [live]);
  useEffect(() => {
    void loadAlerts();
  }, [loadAlerts]);

  // ══════════════════════════════════════════════════════════════════
  // **البثُّ الحيّ — مجموعاً لا نداءً لكلّ حدث** (المشكلة ٢٩)
  // ══════════════════════════════════════════════════════════════════
  //
  // **كان كلُّ تغييرٍ في أيّ طلبٍ يُعيد جلبَ الطلبات والسائقين فوراً** — عشراتُ
  // النداءات في الدقيقة وقت الزحمة. **فتُجمع الأحداثُ المتتاليةُ نصفَ ثانية.**
  const pending = useRef<ReturnType<typeof setTimeout> | null>(null);
  const refreshAll = useCallback(() => {
    void load();
    void loadBoard();
    void loadNew();
  }, [load, loadBoard, loadNew]);
  useLiveEvent((event) => {
    if (event.type === "order") {
      // **والسجلُّ لا يتحدّث وحدَه** (البند ٦) — يقول «في طلبات جديدة» ويُحدَّث بضغطة.
      if (!live) {
        // **وما يخصّ السجلَّ وحدَه** (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧) — طلبٌ انتهى الآن، لا كلُّ حركةٍ في طلبٍ جارٍ.
        const st = (event.order as { status?: string } | undefined)?.status;
        if (st && CLOSED_STATUSES.has(st)) setStale(true);
        return;
      }
      if (pending.current) clearTimeout(pending.current);
      pending.current = setTimeout(refreshAll, 500);
    }
    // **والبثُّ بلا هاتف الزبون** (تدقيقُ ٢٠٢٦-١٠-٢٧) — فتُجلب القائمةُ من بابها بحجب قارئها.
    if (event.type === "alerts" && live) {
      void loadAlerts();
    }
  });
  useEffect(
    () => () => {
      if (pending.current) clearTimeout(pending.current);
    },
    [],
  );
  const liveConnected = useLiveStatus();
  // ══════════════════════════════════════════════════════════════════
  // **ورجوعُ القناة جلبٌ كامل** (المشكلة ٨)
  // ══════════════════════════════════════════════════════════════════
  //
  // **كانت الشارةُ تعود «مباشر» والبطاقاتُ قديمة** — ما وقع أثناء الانقطاع
  // لا يصل حدثُه أبداً.
  const wasConnected = useRef(liveConnected);
  useEffect(() => {
    if (live && liveConnected && !wasConnected.current) {
      refreshAll();
      void loadAlerts();
    }
    wasConnected.current = liveConnected;
  }, [live, liveConnected, refreshAll, loadAlerts]);
  // **وجلبٌ احتياطيٌّ كلَّ دقيقة** — العدّاداتُ والتنبيهاتُ دائماً، **والقائمةُ
  // حين تنقطع القناة.** وهو أيضاً نبضُ «في المكتب أحد» (`users.last_seen_at`)
  // الذي يقرؤه القبولُ التلقائيُّ ليلاً (البند ٨).
  useEffect(() => {
    if (!live) return;
    const id = setInterval(() => {
      void loadBoard();
      void loadNew();
      void loadAlerts();
      if (!liveConnected) void load();
    }, 60_000);
    return () => clearInterval(id);
  }, [live, liveConnected, load, loadBoard, loadNew, loadAlerts]);

  /** **ساعةُ الشاشة** — آخرُ ظهورٍ ومهلةُ الإسناد ودقائقُ التنبيه تُحسب منها (المشكلة ١٨). */
  const now = useNow(30_000);

  // ══════════════════════════════════════════════════════════════════
  // **الصوتُ — للطلب الجديد حتّى «استلمتها»** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٥)
  // ══════════════════════════════════════════════════════════════════
  //
  // **والعالقُ لا يرنّ** — شريطٌ أحمرُ بلا صوت. **والطارئُ يرنّ في شريطه**
  // (`EmergencyBanner`) أعلى كلّ صفحة.
  const canAck = can("orders.intervene");
  const ringer = useRinger(live && canAck && newOrders.length > 0, "rahalgo_orders_sound");

  // **`?id=` يفتح الطلب** — يُجلب فيُبحث برقمه ويُعلَّم (المشكلة ٢١).
  useEffect(() => {
    if (!focusId) return;
    let alive = true;
    api<{ number: number }>(`/api/v1/admin/orders/${focusId}`)
      .then((o) => {
        if (!alive) return;
        setFocusMissing(false);
        setStatus("");
        setAwaiting(false);
        setStage("");
        setBoard("");
        setQuery(String(o.number));
        setPage(1);
      })
      .catch(() => {
        if (alive) setFocusMissing(true);
      });
    return () => {
      alive = false;
    };
  }, [focusId]);

  /** **افتح طلباً بعينه** — تمسح الفلاترَ كلَّها أوّلاً (المشكلة ٢٠). */
  function openOrder(id: string, number: number) {
    setStatus("");
    setAwaiting(false);
    setStage("");
    setBoard("");
    setFocusId(id);
    setQuery(String(number));
    setPage(1);
  }

  // ══════════════════════════════════════════════════════════════════
  // **والأعدادُ تُحفَظ بين الجلبات**
  // ══════════════════════════════════════════════════════════════════
  //
  // **كلُّ ضغطةِ حرفٍ في البحث تُعيد الجلب**، و`data` تصير `null`
  // لحظتَها. **فلو قُرئت الأعدادُ منها لَاختفت البطاقاتُ وعادت مع كلّ
  // حرف** — وشريطٌ يومض ويزيح ما تحته يُتعب العين أكثرَ ممّا يفيد.
  const counts = data?.counts ?? lastCounts.current;
  if (data?.counts) lastCounts.current = data.counts;

  const totalPages = data
    ? Math.max(1, Math.ceil(data.total / data.per_page))
    : 1;

  const columns: DataColumn<OrderRow>[] = [
    {
      // **الرقمُ يميناً والحالةُ يساراً في سطرٍ واحد.**
      //
      // قرارُ المالك (٢٠٢٦-٠٨-٠٤): «الحالةُ فوق بالأعلى يسار رقم الطلب أفضل
      // وأحترافيّ، وتحته الوقتُ والتاريخُ الذي تمّ به الطلب».
      //
      // **وسطرٌ مُعنوَنٌ للحالة كان يُنزلها بين الحقول** — ومن يمسح عشرين
      // بطاقةً يقرأ الحالةَ من طرف عينه، **لا يبحث عنها في قائمةِ حقول.**
      id: "number",
      header: m.admin.ordersPage.number,
      icon: <IconOrder />,
      primary: true,
      // ══════════════════════════════════════════════════════════════
      // **والرقمُ يسارا بشكله الواحد — وتحته تاريخُه**
      // ══════════════════════════════════════════════════════════════
      //
      // (قرارُ المالك ٢٠٢٦-٠٨-١٢: «رقم الطلب على اليسار كما اتّفقنا،
      //  بنفس المربّع الصغير وبنفس اللون، وتحته التاريخ والوقت».)
      //
      // **وكان نصّاً غليظاً يمينا** — والزبونُ يراه مربّعاً بالنبرة
      // يسارا. **وشكلان لشيءٍ واحدٍ في لوحتين** يجعلان من يعمل عليهما
      // يقرأ رقمين مختلفَي الشكل لطلبٍ واحد.
      //
      // **والحالةُ تسبقه في السطر** — أوّلُ الصفّ يمينا، **وهي ما يُمسح
      // به عمودُ الطلبات**: أيُّها ينتظر فعلا.
      // **سطران مرتّبان** (المالك ٢٠٢٦-١٠-٢٢: «طلب عادي ومكتمل… والتفاصيل وطباعة لازم يترتبو
      // بشكل افضل») — فوق: الرقمُ والنوعُ يميناً والحالةُ يساراً، كلٌّ بسطرٍ واحد؛ وتحت: الأزرار.
      cell: (o) => (
        // **والسطرُ يلتفّ على الجوّال** (تدقيقُ ٢٠٢٦-١٠-٢٧) — كان `whitespace-nowrap` على الطرفين
        // فيخرج رأسُ البطاقة عن عرض شاشةٍ ٣٦٠ بكسلاً مع نوعٍ طويل.
        <span className="flex w-full flex-col gap-2">
        <span className="flex w-full flex-wrap items-start justify-between gap-2">
          <span className="flex flex-wrap items-center gap-2">
            <OrderRef number={o.number} at={o.created_at} />
            <KindBadge o={o} />
          </span>
          <span className="flex flex-wrap items-center justify-end gap-1">
            {CLOSED_STATUSES.has(o.status) && <EndBadge o={o} />}
            {/* **والطلبُ الذي فُتح بالرابط يُعلَّم** (المشكلة ٢١). */}
            {focusId === o.id && <Badge variant="accent">{BOARD.focused}</Badge>}
            {/* **وعمرُ الطلب** (قرارُ المالك ٢٠٢٦-١١-٠٣) — للجاري وحدَه. */}
            {live && !o.closed_at && (
              <AgeBadge
                createdAt={o.created_at}
                now={now}
                late={o.ops_stage_late?.[o.ops_stage_at ?? -1] === true}
                warnAfterMin={AGE_WARN_MIN}
              />
            )}
          </span>
        </span>
        {/* **سطرُ السائق بالرأس** (قرارُ المالك ٢٠٢٦-١١-٠٣: «الرقم واخر ظهور والاتصال كلها تصير فوق») —
            اسمُه ورقمُه وآخرُ ظهوره والاتّصال، أو لمن معروضٌ الطلب، أو «بلا سائق». */}
        {o.driver_name ? (
          <span className="flex w-full items-center gap-2 rounded-control bg-success-tint px-2 py-1.5">
            <IconMoto size={16} className="shrink-0 text-success" aria-hidden />
            <DriverLine
              name={o.driver_name}
              phone={o.driver_phone}
              seenAt={o.driver_seen_at}
              now={now}
              staleMin={staleMin}
              hideSeen={!!o.closed_at}
            />
          </span>
        ) : live && !o.closed_at ? (
          <span className="flex w-full items-center gap-2 rounded-control bg-ink-faint px-2 py-1.5 text-sm text-ink-muted">
            <IconMoto size={16} className="shrink-0" aria-hidden />
            {o.status === "dispatching" && (o.offered_driver_name || (o.board?.offer_passed ?? 0) > 0) ? (
              <OfferLine
                name={o.offered_driver_name}
                expiresAt={o.board?.offer_expires_at}
                passed={o.board?.offer_passed ?? 0}
              />
            ) : (
              BOARD.noDriverYet
            )}
          </span>
        ) : null}
        {/* **طلب تعديل من الكابتن بانتظار القرار** (قرارُ المالك ٢٠٢٦-١١-١٠) — والتفصيلُ بالأفعال تحت. */}
        {live && !o.closed_at && o.board?.edit_request_at && (
          <span className="flex w-full items-center gap-2 rounded-control border border-warning-edge bg-warning-tint px-3 py-2 text-sm font-bold text-warning">
            <IconWarning size={16} />
            {m.admin.ordersPage.editRequest.badge}
          </span>
        )}
        {live && !o.closed_at && o.board?.fee_request && (
          <span className="flex w-full items-center gap-2 rounded-control border border-warning-edge bg-warning-tint px-3 py-2 text-sm font-bold text-warning">
            <IconWarning size={16} />
            {m.admin.ordersPage.feeRequest.badge}
          </span>
        )}
        {/* **سطرُ التنبيه تحت الرأس — بلونه، ويغيب حين لا مشكلة** (قرارُ المالك ٢٠٢٦-١١-٠٣). */}
        {(o.board?.emergency_open || (live && o.board?.alert_reason) || (!o.closed_at && o.quote_rejected_at)) && (
          <span className="flex w-full items-center gap-2 rounded-control border border-danger-edge bg-danger-tint px-3 py-2 text-sm font-bold text-danger">
            <IconWarning size={16} />
            {o.board?.emergency_open
              ? BOARD.emergencyBadge
              : live && o.board?.alert_reason
                ? ((m.admin.ordersPage.alertReasons as Record<string, string>)[o.board.alert_reason] ?? o.board.alert_reason)
                : m.admin.ordersPage.quoteRejected}
          </span>
        )}
        </span>
      ),
    },
    {
      // **وعلى الجوّال مرحلةُ الطلب سطراً** (البند ١٥) — العمودُ الجانبيُّ يُطوى هناك.
      id: "mobileStage",
      header: BOARD.mobileStage,
      noLabel: true,
      mobileOnly: true,
      only: "cards",
      hide: (o: OrderRow) => !o.ops_stages?.length,
      cell: (o) => {
        const at = o.ops_stage_at ?? -1;
        const ids = o.ops_stages ?? [];
        const label = (i: number) => (ids[i] ? (STAGE_LABELS[ids[i]] ?? ids[i]) : "");
        return (
          <span className="flex flex-wrap items-center gap-1.5 text-xs">
            {at > 0 && <span className="text-ink-muted">{label(at - 1)}</span>}
            {at > 0 && <span aria-hidden>←</span>}
            <Badge variant={o.ops_stage_late?.[at] ? "danger" : "accent"}>
              {at >= 0 ? label(at) : "—"}
            </Badge>
            {at >= 0 && at < ids.length - 1 && <span aria-hidden>←</span>}
            {at >= 0 && at < ids.length - 1 && (
              <span className="text-ink-muted">{label(at + 1)}</span>
            )}
          </span>
        );
      },
    },
    // ══════════════════════════════════════════════════════════════
    // **ترتيبُ البطاقة** (قرارُ المالك ٢٠٢٦-١١-٠٣): الطريق ← المتجر ← الوقت المقدّر ← الزبون ←
    // الفاتورة ← عمولةُ المنصّة ← الأزرار. والأقسامُ في `CardSections.tsx`.
    // ══════════════════════════════════════════════════════════════
    {
      id: "route",
      header: CARD.route,
      noLabel: true,
      only: "cards",
      cell: (o) => (
        <div className="rounded-control border border-line-soft bg-ink-faint p-3">
          <RouteLine o={o} />
          <DriveLine o={o} />
        </div>
      ),
    },
    {
      id: "store",
      header: CARD.store,
      noLabel: true,
      only: "cards",
      hide: (o: OrderRow) => !hasPickupSection(o),
      cell: (o) =>
        o.parts?.length ? (
          <PartsSection order={o} live={live} onChanged={load} />
        ) : o.wa_amanah ? (
          <AmanahPointsSection o={o} live={live} />
        ) : (
          <StoreSection o={o} live={live} />
        ),
    },
    {
      id: "eta",
      header: CARD.eta,
      noLabel: true,
      only: "cards",
      cell: (o) => <EtaSection o={o} />,
    },
    {
      id: "customer",
      header: CARD.customer,
      noLabel: true,
      only: "cards",
      // **والأمانةُ صندوقاها فوق** — «التسليم لـ» جنب «الاستلام من».
      hide: (o: OrderRow) => !!o.wa_amanah,
      cell: (o) => <CustomerSection o={o} live={live} />,
    },
    {
      // ══════════════════════════════════════════════════════════════
      // **سطرُ السائق تحت الترويسة** (قرارُ المالك ٢٠٢٦-١٠-٠٤، البند ٤)
      // ══════════════════════════════════════════════════════════════
      //
      // **كان شارةً تحت المرحلة في عمودٍ عرضُه ستّةٌ وتسعون بكسلاً** — تلتفّ على
      // ثلاثة أسطر، والاسمُ مكرّرٌ على خطّ المرحلة فوقها. **وفي الطابور يقول
      // لمن معروضٌ الطلبُ الآن وكم بقي** (المشكلة ٢٤).
      id: "driverLine",
      header: BOARD.driverLine,
      icon: <IconUser />,
      noLabel: true,
      only: "table",
      hide: (o: OrderRow) =>
        !o.driver_name &&
        !(o.status === "dispatching" &&
          (o.offered_driver_name || (o.board?.offer_passed ?? 0) > 0)),
      cell: (o) =>
        o.driver_name ? (
          <DriverLine
            name={o.driver_name}
            phone={o.driver_phone}
            seenAt={o.driver_seen_at}
            now={now}
            staleMin={staleMin}
            hideSeen={!!o.closed_at}
          />
        ) : (
          <OfferLine
            name={o.offered_driver_name}
            expiresAt={o.board?.offer_expires_at}
            passed={o.board?.offer_passed ?? 0}
          />
        ),
    },
    {
      // ══════════════════════════════════════════════════════════════
      // **عند باب الزبون — السائقُ يُبلّغ والمكتبُ يقرّر**
      // ══════════════════════════════════════════════════════════════
      //
      // (قرارُ المالك مساءَ ٢٠٢٦-١٠-٠٢، البند ١.) **بعرض البطاقة وقبل
      // الفاتورة**: رجلٌ ينتظر في الشارع أعجلُ من سطور الأصناف.
      id: "door",
      header: m.admin.ordersPage.door.title,
      icon: <IconWarning />,
      block: true,
      // **وفي الطريق حين يُبلّغ السائق** (٢٠٢٦-١٠-٠٣: الزبونُ طلب الإلغاءَ من
      // الدردشة — «وين ألاقي الموضوع بلوحة الإدارة مشان أحلّه؟»). **وبلا بلاغٍ
      // لا لوحة** — كلُّ طلبٍ في الطريق لا يحتاج قراراً.
      // **وعند المتجر حين يُبلّغ** (٢٠٢٦-١٠-٠٣: «ينتظر الإدارة تحلّ المشكلة»).
      hide: (o: OrderRow) => !doorVisible(o) && !ending.has(o.id),
      cell: (o) => (
        <DoorPanel
          orderId={o.id}
          orderNumber={o.number}
          atDoor={o.status === "at_dropoff"}
          atStore={o.status === "at_pickup"}
          beforeStore={o.status === "assigned"}
          // **ولا تبديلَ بعد الاستلام** (PD-8) — طلبٌ أُعيد للطابور بعد طارئ يصل المتجرَ ثانيةً.
          canTransfer={o.kind !== "merchant_delivery" && !o.picked_up_at && !o.parts?.length}
          // **والإلغاءُ بعد التسليم للسائقين للمالك وحدَه في «المنصّة تدير»** (`modes.go`، P5) — كان
          // زرُّه يظهر للموظّف والمحرّكُ يردّه (تدقيقُ الطلبات ٢٠٢٦-١٠-٢٧).
          canCancel={isAdmin || selfManage === true}
          acceptsReturns={o.kind !== "custom" && o.merchant_accepts_returns}
          customerPhone={o.customer_phone}
          driverPhone={o.driver_phone}
          door={o.door}
          cashBanDays={cashBanDays}
          onChanged={load}
          onReturned={setReturnedNumber}
        />
      ),
    },
    {
      // ══════════════════════════════════════════════════════════════
      // **بعد الاستلام زرٌّ واحد: «رجّعه لمتجره» أو «رجّعه للمكتب»** (قرارُ المالك ٢٠٢٦-١١-٠٦)
      // ══════════════════════════════════════════════════════════════
      //
      // **البضاعةُ خرجت من المتجر** (`picked_up_at`) **والطلبُ لم ينتهِ** — والبابُ بابُ غرفة
      // الطوارئ نفسُه (`door-resolution` بنافذته: الذنبُ والسببُ ومن يدفع). **ولا يظهر مع لوحة
      // الباب** — فيها الزرُّ نفسُه، ولا زرّان لفعلٍ واحد.
      id: "returnGoods",
      header: m.admin.ordersPage.door.returnTitle,
      icon: <IconSwap />,
      hide: (o: OrderRow) =>
        !(
          !!o.picked_up_at &&
          AFTER_PICKUP_LIVE.has(o.status) &&
          !doorVisible(o) &&
          !ending.has(o.id)
        ),
      cell: (o) => (
        <DoorPanel
          returnOnly
          orderId={o.id}
          orderNumber={o.number}
          atDoor={false}
          acceptsReturns={o.kind !== "custom" && o.merchant_accepts_returns}
          customerPhone={o.customer_phone}
          driverPhone={o.driver_phone}
          door={o.door}
          cashBanDays={cashBanDays}
          onChanged={load}
          onReturned={setReturnedNumber}
        />
      ),
    },
    {
      // ══════════════════════════════════════════════════════════════
      // **وأين البضاعة بعد العودة** (قرارُ المالك ٢٠٢٦-١٠-٠٣)
      // ══════════════════════════════════════════════════════════════
      //
      // **السائقُ في مشوار إرجاعٍ ثمّ يضغط «سلّمت البضاعة»** — فتقرأ الإدارةُ هنا
      // أين البضاعةُ الآن ومتى وصلت، **قبل أن تحسمها.**
      id: "goodsReturn",
      header: m.admin.ordersPage.goodsReturnTitle,
      icon: <IconSwap />,
      hide: (o: OrderRow) => !(o.status === "failed" && o.return_to),
      cell: (o) => (
        <span className="text-sm">
          {o.goods_handed_at
            ? (o.return_to === "store"
                ? m.admin.ordersPage.goodsHandedStore
                : m.admin.ordersPage.goodsHandedOffice
              ).replace("{t}", fmtTime(o.goods_handed_at))
            : o.return_to === "store"
              ? m.admin.ordersPage.goodsReturningStore
              : m.admin.ordersPage.goodsReturningOffice}
        </span>
      ),
    },
    /* **ولا سطرَ للسائق في البطاقة** — (قرارُ المالك ٢٠٢٦-٠٨-١٢:
       «السائق — لم يُسنَد بعد: احذفها، هي كمان رح تكون بشريط الرحلة»).

       **و«لم يُسنَد بعد» سطرٌ يقول لا شيء**: هو حالُ الطلب لا خبرَ عن
       سائق — **وشريطُ الرحلة يقوله في موضعه** («بانتظار سائق»)، ومعه
       ما قبله وما بعده. */
    {
      // **الفاتورة — أصنافٌ بأسعارها ثمّ إجماليٌّ يشمل التوصيل.**
      //
      // قرارُ المالك (٢٠٢٦-٠٨-٠٤): «الفاتورة، تحتها الأصناف كلُّ صنفٍ بسطر
      // وتحته إضافاتُه، والسعرُ على اليسار مفصَّلاً، **ثمّ السعرُ الإجماليّ
      // للفاتورة مع سعر التوصيل**».
      //
      // **و«قيمةُ الطلب» حُذفت** — «لا فائدةَ منها أساساً»: رقمٌ بين السطور
      // والإجمالي **لا يُسأل عنه أحد**، ومجموعُ السطور يقوله لمن أراده.
      id: "items",
      header: m.admin.ordersPage.invoice,
      icon: <IconOrder />,
      // بعرض البطاقة: قائمةٌ تُقرأ سطراً سطراً لا تُحشَر في خانةٍ ضيّقة
      block: true,
      // **ولا زرَّ فاتورةٍ** — (قرارُ المالك ٢٠٢٦-٠٨-١٢: «الفاتورة ألغِها
      // من الكرت الخاصّ بالطلبات»). **والقائمةُ تحته تقول ما فيه**،
      // **وزرٌّ يفتح ما هو مفتوحٌ فوقه** ضغطةٌ بلا خبرٍ جديد.
      // **والفاتورةُ صندوقٌ بلونها** (المالك ٢٠٢٦-١٠-٢٢) — كالزبون والسائق والمتجر.
      noLabel: true,
      cell: (o) => (
        <Box look="plain" icon={<IconOrder size={14} />} title={m.admin.ordersPage.invoice}>
          <InvoiceList
            o={o}
            onChanged={load}
            canEdit={can("orders.intervene")}
            // **وتُعدَّل من البطاقة** (قرارُ المالك ٢٠٢٦-١١-٠٣) — بشرط زرّ «تعديل الطلب» نفسِه.
            editable={
              can("orders.intervene") &&
              o.kind === "standard" &&
              !CLOSED_STATUSES.has(o.status) &&
              (!o.picked_up_at || can("orders.edit_after_pickup"))
            }
          />
        </Box>
      ),
    },
    {
      // **عمولةُ المنصّة تحت الفاتورة** (قرارُ المالك ٢٠٢٦-١١-٠٣) — من التوصيل ومن المتجر،
      // ثمّ ما يقبضه السائقُ وما يسلّمه للمكتب كما كان.
      id: "commission",
      header: CARD.commissions,
      icon: <IconOrder />,
      block: true,
      only: "cards",
      noLabel: true,
      cell: (o) => (
        <Box look="plain" icon={<IconOrder size={14} />} title={CARD.commissions}>
          <CommissionSection o={o} />
        </Box>
      ),
    },
    {
      // **السائق وأجرُه — أو أجرةُ التوصيل قبل أن يُسنَد أحد.**
      // الطلبُ يولد بلا سائق، والخانةُ الفارغة لا تقول شيئاً: فيُعرض ما يُدفع
      // عن التوصيل حتى يُعرف من سيقبضه.
      // **إثباتُ التسليم — وهو موضعُ الحسم في كلّ نزاعٍ على «لم يصلني».**
      //
      // **والمسافةُ أهمُّ من الصورة**: صورةُ بابٍ قد تكون لأيّ باب، **وصورةٌ
      // على بُعد أمتارٍ من عنوان الزبون بيّنة.** ولذلك تُعرض بالرقم لا بحكم.
      //
      // **ولا يُخفى تعذّرُ الصورة**: كلمةُ السائق تُقرأ يومَ النزاع، **ومن
      // تخطّى عشراً يُقرأ ذلك في صفّه.**
      // **ولا يُعرض قبل أن يكون له معنى.**
      //
      // إثباتُ التسليم لا يوجد إلّا بعد أن يسلّم السائقُ أو يتعذّر عليه.
      // **وسطرٌ فارغٌ في طلبٍ لم يُقبل بعد يُسأل عنه ولا جواب** — «كيف والطلبُ
      // لسّا ما وافقنا عليه أساساً؟» (المالك ٢٠٢٦-٠٨-٠٤).
      //
      // **وملاحظةُ الزبون تبقى** — كُتبت لحظةَ الطلب وتُقرأ من أوّله.
      id: "proof",
      header: m.admin.ordersPage.proof,
      icon: <IconCamera />,
      block: true,
      // **ويظهر بما وقع لا فارغاً** (المالك ٢٠٢٦-١٠-٢٢): صورةٌ إن صُوّر، أو «بكود التسليم»
      // إن كان الكودُ مُلزَماً، أو سببُ الإعفاء — **وبلا شيءٍ من ذلك لا قسمَ أصلاً.**
      hide: (o: OrderRow) =>
        !PROOF_STATUSES.has(o.status) ||
        (!o.proof_url && !o.proof_skip_reason && !o.board?.delivered_by_code),
      // **«بكود التسليم» من الطلب نفسِه** (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧) — كان من الإعداد الحاليّ، فطلبٌ
      // قديمٌ سُلّم قبل إلزام الكود يُقال عنه «بالكود»، ومن لا يقرأ الإعدادات لا يراه أبداً.
      cell: (o) => {
        if (!o.proof_url && !o.proof_skip_reason && o.board?.delivered_by_code) {
          return <span className="text-xs font-medium text-success">{m.admin.ordersPage.proofByCode}</span>;
        }
        if (o.proof_skip_reason) {
          return (
            <span className="text-xs text-warning">
              {m.admin.ordersPage.proofSkipped} {o.proof_skip_reason}
            </span>
          );
        }
        if (!o.proof_url)
          return <span className="text-xs text-ink-muted">—</span>;
        const noGps = (o.proof_meters ?? -1) < 0;
        const away = Math.round(o.proof_meters ?? 0);
        return (
          <span className="flex flex-wrap items-center gap-2">
            {/* **ومسارُ الوسائط يُحوَّل إلى رابطٍ كامل.**
                كان يُوضع كما جاء — `/media/…` — **فيطلبه المتصفّح من منفذ
                اللوحة (3001) لا من المحرّك (8080)** فيردّ 404. **وصورةٌ
                مكسورةٌ في إثبات تسليمٍ تعني أنّ الإثباتَ غيرُ موجود.** */}
            <a
              href={mediaUrl(o.proof_url) ?? undefined}
              target="_blank"
              rel="noreferrer"
            >
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img
                src={mediaUrl(o.proof_url) ?? ""}
                alt=""
                loading="lazy"
                className="h-16 w-16 rounded-control border border-line object-cover"
              />
            </a>
            <span className="flex flex-col gap-1">
              {/* ══════════════════════════════════════════════════
                  **وموضعٌ مزيَّفٌ يُقال، لا يُبتلع صامتاً**
                  ══════════════════════════════════════════════════

                  **(قِيس ٢٠٢٦-٠٩-٠٢: لا فحصَ للتزييف في المنصّة
                  كلِّها.)** وتطبيقاتُ التزييف مجّانيّةٌ في المتجر،
                  **فيضع السائقُ موضعَه عند بيت الزبون وهو في بيته.**

                  **والمحرّكُ يرفض النقطةَ فلا مسافةَ تُقاس** —
                  ويبقى الوسمُ ليقرأه المكتب. */}
              {o.proof_mocked ? (
                <Badge variant="danger">{m.admin.ordersPage.proofMocked}</Badge>
              ) : noGps ? (
                <Badge variant="neutral">{m.admin.ordersPage.proofNoGps}</Badge>
              ) : (
                <Badge variant={away <= 150 ? "success" : "warning"}>
                  {m.admin.ordersPage.proofMeters.replace("{n}", fmtNum(away))}
                </Badge>
              )}
              {o.proof_taken_at && (
                <span className="text-2xs text-ink-muted" dir="ltr">
                  {fmtDateTime(o.proof_taken_at)}
                </span>
              )}
            </span>
          </span>
        );
      },
    },
  ];

  // **وكلُّ قسمٍ مربّعٌ بلونه** (المالك ٢٠٢٦-١٠-٢٢) — يرسمه قسمُه نفسُه (`CardSections.tsx`).
  const cardColumns = columns;
  /** **سطرُ إثبات التسليم** — نفسُه في بطاقة السجلّ الخفيفة. */
  const proofCol = columns.find((c) => c.id === "proof");
  const goodsCol = columns.find((c) => c.id === "goodsReturn");

  // ══════════════════════════════════════════════════════════════════
  // **التصميمُ الاحترافيّ** (قرارُ المالك ٢٠٢٦-١٠-٢٧: «بدي الصبح لاقي اللوحة كلها احترافية»)
  // ══════════════════════════════════════════════════════════════════
  //
  // رأسٌ موحّدٌ بسطر شرح · أرقامٌ تُضغط فتفلتر · فلاترُ في بطاقةٍ واحدة · بطاقةٌ لكلّ طلب ·
  // وفراغٌ بدائرةٍ ملوّنةٍ وجملةٍ تساعد. **والشروطُ كلُّها في الخادم كما كانت.**
  const rows = data?.orders ?? [];
  const C = counts ?? {};
  const closedTotal = Object.values(C).reduce((x, y) => x + y, 0);
  const historyFiltered = filtered || searching || status !== "";
  const liveFiltered = !!(awaiting || status || stage || board || focusId);
  const pickStatus = (k: string) => {
    setStatus(status === k ? "" : k);
    setPage(1);
  };
  const pickBoard = (k: string) => {
    setBoard(board === k ? "" : k);
    setStatus("");
    setAwaiting(false);
    setStage("");
    setFocusId("");
    setFocusMissing(false);
    setQuery("");
    setPage(1);
  };
  const clearLive = () => {
    setAwaiting(false);
    setStatus("");
    setStage("");
    setBoard("");
    setFocusId("");
    setFocusMissing(false);
    if (focusId) setQuery("");
    setPage(1);
  };
  const liveFilterLabel = awaiting
    ? m.admin.ordersPage.awaitingFilter
    : board
      ? ((BOARD.counters as Record<string, string>)[board] ?? board)
      : stage
        ? ((m.admin.home.stage as Record<string, string>)[stage] ?? stage)
        : focusId
          ? BOARD.focused
          : (OFFICE_STATUS[status] ?? status);
  const tone = (n: number | undefined, hot: TileTone): TileTone => ((n ?? 0) > 0 ? hot : "muted");
  const LIVE_TILES: { k: (typeof COUNTER_FILTERS)[number]; icon: typeof IconBell; hot: TileTone }[] = [
    { k: "awaiting_accept", icon: IconBell, hot: "accent" },
    { k: "awaiting_driver", icon: IconHourglass, hot: "warning" },
    { k: "on_the_way", icon: IconMoto, hot: "success" },
    { k: "at_door", icon: IconLocation, hot: "warning" },
    { k: "reports", icon: IconWarning, hot: "danger" },
    { k: "stuck", icon: IconError, hot: "danger" },
  ];
  const HISTORY_COUNTS: { k: string; label: string }[] = [
    { k: "delivered", label: H.countDelivered },
    { k: "failed", label: H.countFailed },
    { k: "cancelled", label: H.countCancelled },
    { k: "rejected", label: H.countRejected },
    // **و«مسترجع» صفرٌ دائماً اليوم** — لا استرجاعَ من الشاشة؛ فيغيب حين لا شيءَ فيه.
    ...((C.refunded ?? 0) > 0 ? [{ k: "refunded", label: H.countRefunded }] : []),
  ];
  const kindChips = [
    { id: "", label: H.kindAll },
    { id: "standard", label: H.kindStandard },
    // **«مشتريات» و«أمانة» منفصلان** (قرارُ المالك ٢٠٢٦-١٠-٢٧) — و`custom` القديمُ
    // يبقى يعمل في الروابط القديمة على المحرّك.
    { id: "custom_purchase", label: H.kindPurchase },
    { id: "custom_amanah", label: H.kindAmanah },
    { id: "merchant_delivery", label: H.kindDelivery },
    // **«طلبات الواتساب»** (قرارُ المالك ٢٠٢٦-١١-٠٥) — و«توصيلات المتاجر» لم تعد تشملها.
    { id: "whatsapp", label: H.kindWhatsApp },
  ];
  const payChips = [
    { id: "", label: H.payAll },
    { id: "cash", label: H.payCash },
    { id: "wallet", label: H.payWallet },
  ];
  const periodChips = [
    { id: "", label: m.admin.ordersPage.range.all },
    ...presets.map((p) => ({ id: p.id, label: p.label })),
    { id: "custom", label: m.admin.ordersPage.range.custom },
  ];
  const periodValue = customRange || showDates ? "custom" : activePreset;
  const pickPeriod = (id: string) => {
    setPage(1);
    if (id === "custom") {
      setCustomRange(true);
      return;
    }
    setCustomRange(false);
    const p = presets.find((x) => x.id === id);
    setFrom(p ? p.from : "");
    setTo(p ? p.to : "");
  };
  const clearHistory = () => {
    setCustomRange(false);
    clearAll();
  };
  const showEmpty =
    !inverted && !(error && rows.length === 0) && !!data && rows.length === 0 && (live || !loading);

  return (
    <div>
      {/* ══════════════════════════════════════════════════════════
          **الرأس** — العنوانُ وسطرُ الشرح، والأفعالُ تلتفّ على الجوّال
          ══════════════════════════════════════════════════════════ */}
      {!live && (
        <PageHero<string>
          icon={IconOrder}
          title={m.admin.ordersPage.historyTitle}
          actions={
            <>
              {can("finance.export") && (
                <Button
                  variant="secondary"
                  disabled={exporting || inverted}
                  title={H.exportHint}
                  onClick={() => void exportList()}
                >
                  {H.export}
                </Button>
              )}
              <Button variant="secondary" onClick={() => void load()}>
                {H.refresh}
              </Button>
            </>
          }
        />
      )}
      {live && (
        <PageHero<string>
          icon={IconOrder}
          title={m.admin.ordersPage.title}
          subtitle={BOARD.subtitle}
          /* **زرُّ «تحديث» كالسجلّ** — اللوحةُ تتحدّث وحدَها، والزرُّ لمن فاته حدث (دفعةُ التصميم ١). */
          actions={
            <Button variant="secondary" onClick={refreshAll}>
              {H.refresh}
            </Button>
          }
          titleExtra={
            <Badge variant={liveConnected ? "success" : "danger"} className="gap-1.5 py-1">
              <span className={`h-2 w-2 rounded-badge ${liveConnected ? "animate-pulse bg-success" : "bg-danger"}`} />
              {liveConnected ? m.admin.ordersPage.live : m.admin.ordersPage.liveOff}
            </Badge>
          }
        >
          {/* **والمفتاحان في سطرٍ يلتفّ** (تدقيقُ ٢٠٢٦-١٠-٢٧) — كانا على طرف الرأس فيخرجان عن الشاشة. */}
          <div className="flex flex-wrap items-center gap-2">
            <AutoModeToggle
              compact
              className=""
              settingKey="orders.auto_transfer"
              minutesKey="orders.unattended_auto_accept_min"
              label={m.admin.autoMode.ordersLabel}
              hint={m.admin.autoMode.ordersHint}
            />
            {/* **وزرُّ الصوت أوّلَ الدوام** — المتصفّحُ لا يُسمع شيئاً قبل ضغطة (البند ٥). */}
            {canAck && (
              <SoundButton
                enabled={ringer.enabled}
                unlocked={ringer.unlocked}
                onEnable={ringer.unlock}
                onToggle={ringer.setEnabled}
              />
            )}
          </div>
        </PageHero>
      )}

      {/* ══════════════════════════════════════════════════════════
          **الأرقامُ تُضغط فتفلتر** — بشرط الخادم نفسِه الذي عدّها
          ══════════════════════════════════════════════════════════ */}
      {live && countsFailed && !counts0 && (
        <BoardCounters counts={null} active={board} failed onRetry={() => void loadBoard()} onPick={() => undefined} />
      )}
      {live && counts0 && (
        <div role="group" aria-label={BOARD.countersLabel} className="mb-4 grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6">
          {LIVE_TILES.map(({ k, icon, hot }) => (
            <div key={k} className={`grid ${board === k ? "rounded-card ring-2 ring-accent" : ""}`}>
              <Tile
                icon={icon}
                label={(BOARD.counters as Record<string, string>)[k] ?? k}
                value={fmtNum(counts0[k] ?? 0)}
                tone={tone(counts0[k], hot)}
                onClick={() => pickBoard(k)}
              />
            </div>
          ))}
        </div>
      )}
      {/* **«الموقع المباشر اليوم»** (قرارُ المالك ٢٠٢٦-١١-١٨) — يتحدّث مع عدّادات اللوحة. */}
      {live && counts0 && <LiveShareStats tick={liveStatsTick} />}
      {/* **أعدادُ الحالات سطرٌ صغير** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — «الكل 9 · تسلّم 4 · فشل 2 …»، وكلُّ رقمٍ
          يُضغط فيفلتر، والمختارُ مُعلَّم. **و«مسترجع» يغيب حين لا شيءَ فيه.** */}
      {!live && counts && !inverted && (
        <div className="mb-3 flex flex-wrap items-center gap-2 text-sm">
          {[{ k: "", label: H.countAll, n: closedTotal }, ...HISTORY_COUNTS.map((c) => ({ ...c, n: C[c.k] ?? 0 }))].map(
            ({ k, label, n }) => {
              const on = status === k;
              // **ولكلّ حالةٍ لونُها** (ملاحظةُ المالك ٢٠٢٦-١٠-٣١) — نقطةٌ صغيرةٌ قبل الاسم.
              const dot =
                k === "delivered" ? "text-success" : k === "failed" ? "text-danger" : k === "cancelled" ? "text-warning" : "text-ink-muted";
              return (
                <button
                  key={k || "all"}
                  type="button"
                  aria-pressed={on}
                  onClick={() => pickStatus(k)}
                  className={`inline-flex items-center gap-2 rounded-full border px-3 py-1.5 transition-colors ${
                    on ? "border-accent bg-accent font-bold text-on-bright" : "border-line-soft bg-surface text-ink hover:border-accent"
                  }`}
                >
                  {k && <span aria-hidden className={`h-2 w-2 rounded-full bg-current ${on ? "" : dot}`} />}
                  <span>{label}</span>
                  <span
                    className={`min-w-6 rounded-full px-1.5 text-center text-xs font-bold tabular-nums ${
                      on ? "bg-surface text-accent-text" : "bg-field text-ink"
                    }`}
                  >
                    {fmtNum(n)}
                  </span>
                </button>
              );
            },
          )}
        </div>
      )}

      {/* **ولا شريطَ طوارئ هنا** — شريطُ اللوحة العامّ (`layout.tsx`) يظهر لكلّ من يملك الطوارئ،
          وكان يُرسم هنا مرّةً ثانيةً لمن لا يملك الدعم (دفعةُ التصميم ١). */}

      {/* **«بدها انتباهك» بطاقةٌ واحدة** (تدقيقُ ٢٠٢٦-١٠-٢٧) — الجديدةُ والعالقةُ بقسمين، بدل شرائطَ
          فوق بعضها قبل أن تصل الطلبات. */}
      {/* **ولا بطاقةَ «بدها انتباهك»** (قرارُ المالك ٢٠٢٦-١١-٠٣: «كلها ماتلزم اصلا») — العالقُ له عدّادُه فوق. */}

      {!live && stale && (
        <Alert tone="info" className="mb-4">
          <span className="flex flex-wrap items-center gap-2">
            {H.newStrip}
            <Button variant="secondary" onClick={() => void load()}>
              {H.refresh}
            </Button>
          </span>
        </Alert>
      )}
      {exportErr && (
        <Alert tone="warning" className="mb-4" onDismiss={() => setExportErr("")}>
          {exportErr}
        </Alert>
      )}

      {/* ══════════════════════════════════════════════════════════
          **الفلاترُ في بطاقةٍ واحدة** — البحثُ أوّلاً ثمّ ما يضيّق
          ══════════════════════════════════════════════════════════ */}
      {live && (
        <section className="surface mb-4 flex flex-wrap items-center gap-2 p-3">
          <div className="w-full sm:w-72">
            <Input
              icon={<IconSearch />}
              placeholder={m.admin.ordersPage.searchPlaceholder}
              value={query}
              onChange={(e) => {
                setQuery(e.target.value);
                setPage(1);
              }}
            />
          </div>
          {/* **والفلترُ الفعّالُ شريحةٌ تُمسح** — من الرئيسيّة أو من رقمٍ ضُغط. */}
          {liveFiltered && (
            <span className="inline-flex flex-wrap items-center gap-2 text-sm">
              <span className="text-ink-muted">{BOARD.activeFilter}:</span>
              <Badge variant="accent">{liveFilterLabel}</Badge>
              <Button variant="secondary" onClick={clearLive}>
                {BOARD.showAll}
              </Button>
            </span>
          )}
        </section>
      )}

      {/* ══════════════════════════════════════════════════════════
          **مُرشِّحاتُ السجلّ في سطرٍ واحد** (قرارُ المالك ٢٠٢٦-١٠-٣٠: «الشكل بشع») — البحثُ بعرض
          الصفحة، وتحته المدّةُ والنوعُ والدفعُ والمتجرُ والسائقُ قوائمَ صغيرة، ومربّعا «متأخرة» و«العمولة
          ممحية». **ولا سطرَ شرحٍ تحتها**، وتلتفّ على الجوّال وحدَه.
          ══════════════════════════════════════════════════════════ */}
      {!live && (
        <section className="surface relative z-30 mb-3 flex flex-col gap-2 p-3">
          <Input
            icon={<IconSearch />}
            placeholder={H.searchPlaceholder}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setPage(1);
            }}
          />
          <div className="flex flex-wrap items-center gap-2">
            <Select
              aria-label={H.periodLabel}
              className="!w-auto"
              value={periodValue}
              onChange={(e) => pickPeriod(e.target.value)}
            >
              {periodChips.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.id === "" ? `${H.periodLabel}: ${c.label}` : c.label}
                </option>
              ))}
            </Select>
            {showDates && (
              <span className="flex flex-wrap items-center gap-1.5">
                <input
                  id="h-from"
                  type="date"
                  aria-label={m.admin.ordersPage.range.from}
                  className="rounded-control border border-line bg-field px-2 py-1.5 text-sm outline-none focus:border-primary"
                  value={from}
                  onChange={(e) => {
                    setFrom(e.target.value);
                    setPage(1);
                  }}
                />
                <span aria-hidden className="text-ink-muted">←</span>
                <input
                  id="h-to"
                  type="date"
                  aria-label={m.admin.ordersPage.range.to}
                  className="rounded-control border border-line bg-field px-2 py-1.5 text-sm outline-none focus:border-primary"
                  value={to}
                  onChange={(e) => {
                    setTo(e.target.value);
                    setPage(1);
                  }}
                />
              </span>
            )}
            <Select
              aria-label={H.kindLabel}
              className="!w-auto"
              value={kind}
              onChange={(e) => {
                setKind(e.target.value);
                setPage(1);
              }}
            >
              {kindChips.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.label}
                </option>
              ))}
            </Select>
            <Select
              aria-label={H.payLabel}
              className="!w-auto"
              value={pay}
              onChange={(e) => {
                setPay(e.target.value);
                setPage(1);
              }}
            >
              {payChips.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.label}
                </option>
              ))}
            </Select>
            {storesState === "ok" && storeList.length > 0 && (
              <SearchSelect
                className="w-full sm:w-52"
                ariaLabel={m.admin.ordersPage.range.allStores}
                allLabel={m.admin.ordersPage.range.allStores}
                value={merchantId}
                options={storeList.map((x) => ({ value: x.id, label: storeLabel(x.name, x.number) }))}
                onChange={(v) => {
                  setMerchantId(v);
                  setPage(1);
                }}
              />
            )}
            {driversState === "ok" && driverList.length > 0 && (
              <SearchSelect
                className="w-full sm:w-52"
                ariaLabel={m.admin.ordersPage.range.allDrivers}
                allLabel={m.admin.ordersPage.range.allDrivers}
                value={driverId}
                options={driverList.map((d) => ({ value: d.id, label: d.full_name || d.phone }))}
                onChange={(v) => {
                  setDriverId(v);
                  setPage(1);
                }}
              />
            )}
            <Checkbox
              id="h-late"
              label={H.lateOnly}
              checked={lateOnly}
              onChange={(e) => {
                setLateOnly(e.target.checked);
                setPage(1);
              }}
            />
            <Checkbox
              id="h-waived"
              label={H.waivedOnly}
              checked={waivedOnly}
              onChange={(e) => {
                setWaivedOnly(e.target.checked);
                setPage(1);
              }}
            />
            {historyFiltered && (
              <button type="button" className="inline-action" onClick={clearHistory}>
                {H.clearFilters}
              </button>
            )}
          </div>
        </section>
      )}

      {inverted && (
        <Alert tone="warning" className="mb-4">
          {H.invertedRange}
        </Alert>
      )}

      {error && (
        <Alert className="mb-4">
          <span className="flex flex-wrap items-center gap-2">
            {BOARD.loadFailed}
            {m.common.listSeparator}
            {error}
            <Button variant="secondary" onClick={() => void load()}>
              {BOARD.retry}
            </Button>
          </span>
        </Alert>
      )}
      {/* **وحالٌ منتهيةٌ على شاشة العمل تُفسَّر** (المشكلة ٣٠) — كانت تعود فارغةً بلا كلمة. */}
      {live && status && CLOSED_STATUSES.has(status) && (
        <Alert tone="info" className="mb-4">
          <span className="flex flex-wrap items-center gap-2">
            {BOARD.closedOnLive}
            <Link href={`/dashboard/history?status=${status}`} className="font-medium underline">
              {BOARD.openHistory}
            </Link>
          </span>
        </Alert>
      )}
      {focusMissing && (
        <Alert tone="warning" className="mb-4">
          {BOARD.focusMissing}
        </Alert>
      )}

      {/* **وبعد «عُد إلى المكتب» تبقى البضاعةُ معلّقة** — تُسوّى حين تصل
          المكتب، **ومن يملك المالَ يسوّيها من الطلب نفسِه.** */}
      {returnedNumber !== null && (
        <Alert
          tone="info"
          className="mb-4"
          // **ورقمُ الطلب بلا فاصلة آلاف** (تدقيقُ ٢٠٢٦-١٠-٢٧) — كما يُكتب في كلّ مكانٍ ويُبحث به.
          title={m.admin.ordersPage.door.returnedTitle.replace("{n}", `#${returnedNumber}`)}
          onDismiss={() => setReturnedNumber(null)}
        >
          <p>{m.admin.ordersPage.door.returnedBody}</p>
          {/* **والعمليّاتُ تؤكّد مكانَ البضاعة بعد «سلّمت البضاعة»، والماليّةُ تكتب
              التعويض** (البند ١٢) — فالرابطُ لمن يملك أيّاً منهما. */}
          {can("orders.intervene") || can("finance.manage") ? (
            <>
              <p className="mt-1">{BOARD.returnedOps}</p>
              <Link
                href={`/dashboard/history?q=${returnedNumber}`}
                className="mt-1 inline-block font-medium underline"
              >
                {m.admin.ordersPage.door.settleGoods}
              </Link>
            </>
          ) : (
            <p className="mt-1">{m.admin.ordersPage.door.returnedFinanceOnly}</p>
          )}
        </Alert>
      )}

      {/* **والخطأُ وحدَه لا «لا طلبات» تحته** (المشكلة ١٦) · **وفراغُ الفلتر يقول
          «امسح الفلاتر»** (المشكلة ١٨) · **والمدى المقلوبُ لا قائمةَ له.** */}
      {inverted || (error && rows.length === 0) ? null : showEmpty ? (
        live ? (
          <EmptyBox
            tone={liveFiltered || searching ? "muted" : "success"}
            title={liveFiltered || searching ? BOARD.emptyFiltered : BOARD.emptyLive}
            hint={liveFiltered || searching ? BOARD.emptyFilteredHint : BOARD.emptyLiveHint}
            action={
              liveFiltered || searching ? (
                <Button
                  variant="secondary"
                  onClick={() => {
                    clearLive();
                    setQuery("");
                  }}
                >
                  {BOARD.showAll}
                </Button>
              ) : undefined
            }
          />
        ) : (
          <EmptyBox
            tone={historyFiltered ? "muted" : "success"}
            title={historyFiltered ? H.emptyFiltered : H.emptyAll}
            action={
              historyFiltered ? (
                <Button variant="secondary" onClick={clearHistory}>
                  {H.clearFilters}
                </Button>
              ) : undefined
            }
          />
        )
      ) : !live ? (
        // ══════════════════════════════════════════════════════════
        // **بطاقةُ السجلّ الخفيفة** (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧) — شو صار وليش، ومن أين لمين،
        // والإجماليُّ كبيراً، وزرّان بعرض البطاقة. **والفاتورةُ والمسارُ من «التفاصيل».**
        // **والقائمةُ القديمةُ تبقى ظاهرةً وقت التحميل** — فلا ترجف مع كلّ حرفٍ في البحث.
        // ══════════════════════════════════════════════════════════
        <>
          {loading && data && (
            <p className="mb-2 flex items-center gap-1.5 text-xs text-ink-muted" aria-live="polite">
              <span className="h-2 w-2 animate-pulse rounded-badge bg-accent" />
              {H.updating}
            </p>
          )}
          {!data && loading ? (
            <LoadingState />
          ) : (
            <ul className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
              {rows.map((o) => (
                <HistoryCard
                  key={o.id}
                  o={o}
                  focused={focusId === o.id}
                  now={now}
                  staleMin={staleMin}
                  proof={proofCol && !proofCol.hide?.(o) ? proofCol.cell(o) : null}
                  goods={goodsCol && !goodsCol.hide?.(o) ? goodsCol.cell(o) : null}
                  onDetails={() => {
                    // **وفتحُ التفاصيل يُسكت رنينَ طلبٍ جديدٍ ظهر بالبحث** — لمن يملك التدخّل وحدَه
                    // (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧: كان يُردّ ٤٠٣ صامتاً للماليّة).
                    if (canAck && o.status === "pending" && o.board && !o.board.seen_at) {
                      void api(`/api/v1/admin/orders/${o.id}/seen`, { method: "POST", body: "{}" }).catch(() => {});
                    }
                    setPanelId(o.id);
                  }}
                  actions={
                    <OrderActions
                      o={o}
                      onChanged={load}
                      selfManage={selfManage === true}
                      isAdmin={isAdmin}
                      assignAfterMin={assignAfterMin}
                      onShift={onShift}
                      now={now}
                      requirePhoto={delivery.photo}
                      codeRequired={delivery.code}
                    />
                  }
                />
              ))}
            </ul>
          )}
        </>
      ) : (
        <DataView
          items={rows}
          loading={data === null && !error}
          getKey={(o) => o.id}
          columns={cardColumns}
          // **والبطاقاتُ وحدَها** — (قرارُ المالك ٢٠٢٦-٠٨-١٢: «ألغِ عرضَ
          // الجدول من قسم الطلبات وسجلّه»).
          view="cards"
          // **ومسارُ الطلب عمودٌ في طرف البطاقة** (قرارُ المالك ٢٠٢٦-٠٨-١٢) — والمراحلُ من
          // المحرّك (`ops_stages`)، **وطلبٌ بلا مسارٍ لا يُرسم له عمودٌ فارغ.**
          strip={(o) =>
            o.ops_stages?.length ? (
              <OrderTrackH
                stages={o.ops_stages.map((id, i) => ({
                  id,
                  // **أسماءٌ قصيرة بالشريط** (قرارُ المالك ٢٠٢٦-١١-٠٣: «اختصرهن») — كانت تنزل لثلاثة أسطر.
                  label: (m.admin.ordersPage.stageShort as Record<string, string>)[id] ?? STAGE_LABELS[id] ?? id,
                  // **والساعةُ تُنسَّق في المعجم** — منطقةُ دمشق وصيغتُها موضعٌ واحد.
                  at: o.ops_stage_times?.[i] ? fmtTime(o.ops_stage_times[i]!) : null,
                  // **والمدّةُ فرقُ طابعَي وقت** — والحكمُ بالتأخير من المحرّك.
                  span: spanOf(o.ops_stage_times, i),
                  late: o.ops_stage_late?.[i] ?? null,
                  // **ولا اسمَ سائقٍ في العمود** (البند ٤) — سطرُه تحت ترويسة البطاقة.
                  note: null,
                }))}
                current={o.ops_stage_at ?? -1}
              />
            ) : null
          }
          empty={BOARD.emptyLive}
          actionsLayout="grid"
          stack
          actions={(o) => (
            <OrderActions
              o={o}
              onChanged={load}
              // **والفراغُ أثناء التحميل يُقرأ «المنصة تدير»** — فلا يومض زرٌّ ثمّ يختفي.
              selfManage={selfManage === true}
              isAdmin={isAdmin}
              assignAfterMin={assignAfterMin}
              onShift={onShift}
              now={now}
              requirePhoto={delivery.photo}
              codeRequired={delivery.code}
              onEnd={() => setEnding((prev) => new Set(prev).add(o.id))}
            />
          )}
        />
      )}

      {!live && panelId && <OrderDetailPanel orderId={panelId} onClose={() => setPanelId("")} />}

      {/* **ولا سطرَ إجماليٍّ تحت القائمة** (قرارُ المالك ٢٠٢٦-٠٨-١٣) — والترقيمُ من المكوّن المشترك،
          **ولا يظهر لصفحةٍ واحدة.** */}
      {data && !inverted && data.total > data.per_page && (
        <div className="mt-4 flex justify-center">
          <Pagination page={page} total={data.total} perPage={data.per_page} onChange={setPage} />
        </div>
      )}
    </div>
  );
}

/**
 * **فراغٌ يساعد** (تدقيقُ ٢٠٢٦-١٠-٢٧) — دائرةٌ ملوّنةٌ وعنوانٌ وجملةٌ تقول ماذا تفعل، كصفحة السحوبات.
 */
function EmptyBox({
  tone,
  title,
  hint,
  action,
}: {
  tone: "success" | "muted";
  title: string;
  hint?: string;
  action?: React.ReactNode;
}) {
  return (
    <section className="surface flex flex-col items-center gap-3 p-8 text-center">
      <span
        className={`inline-flex h-16 w-16 items-center justify-center rounded-full ${
          tone === "success" ? "bg-success-solid text-on-solid" : "bg-field text-ink-muted"
        }`}
      >
        {tone === "success" ? <IconSuccess size={28} /> : <IconSearch size={28} />}
      </span>
      <h2 className="heading-section">{title}</h2>
      {hint && <p className="max-w-md text-sm text-ink-muted">{hint}</p>}
      {action}
    </section>
  );
}

/** **لونُ النهاية** — أخضرُ للمسلَّم، أحمرُ للفشل، برتقاليٌّ للملغى والمرفوض، بنفسجيٌّ للمسترجع. */
const END_TINT: Record<string, string> = {
  delivered: "bg-success-solid",
  failed: "bg-danger-solid",
  cancelled: "bg-warning-solid",
  rejected: "bg-warning-solid",
  refunded: "bg-violet-solid",
};

/**
 * **شارةُ ما انتهى إليه الطلب** (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧) — الحالةُ نفسُها بلونها، لا «من أنهاه» وحدَه:
 * كان الفاشلُ يُقرأ «أنهته الإدارة» بالأحمر فلا يُعرف أفشل أم أُلغي. **ومع المسلَّم مدّتُه** (المالك
 * ٢٠٢٦-١٠-٢٢: «كم دقيقة استغرق من أول الطلب للتسليم»)، **والكتابةُ بيضاءُ على تعبئة** (المالك ٢٠٢٦-١٠-٢٢).
 */
function EndBadge({ o }: { o: OrderRow }) {
  return (
    <span className={`rounded-badge px-2.5 py-1 text-xs font-bold text-on-solid ${END_TINT[o.status] ?? "bg-ink-muted"}`}>
      {OFFICE_STATUS[o.status] ?? STATUS_LABELS[o.status] ?? o.status}
      {o.status === "delivered" && o.closed_at && ` · ${tookText(o.created_at, o.closed_at)}`}
    </span>
  );
}

const FAILS: Record<string, string> = m.common.failReasons;
const DOOR_REPORTS: Record<string, string> = m.admin.ordersPage.door.reports;
const FAULT_LABELS: Record<string, string> = m.admin.ordersPage.door.faults;

/**
 * **بطاقةُ طلبٍ في السجلّ** — للقراءة السريعة: الرقمُ والنوعُ وما انتهى إليه، ثمّ مين أنهاه وليش،
 * ثمّ من المتجر للزبون والسائق، ثمّ الإجماليُّ كبيراً، وزرّان بعرض البطاقة.
 */
function HistoryCard({
  o,
  focused,
  proof,
  goods,
  actions,
  onDetails,
  now,
  staleMin,
}: {
  o: OrderRow;
  focused: boolean;
  proof: React.ReactNode;
  goods: React.ReactNode;
  actions: React.ReactNode;
  onDetails: () => void;
  now: number;
  staleMin: number;
}) {
  const C = H.card;
  const closed = CLOSED_STATUSES.has(o.status);
  const delivered = o.status === "delivered" || o.status === "refunded";
  const ended = closed && o.status !== "delivered";
  const reason = o.cancel_reason || (o.fail_reason ? (DOOR_REPORTS[o.fail_reason] ?? FAILS[o.fail_reason] ?? o.fail_reason) : "");
  const who = o.ended_by ? (ENDED_BY[o.ended_by] ?? o.ended_by) : H.endedBySystem;
  const muted = o.status === "cancelled" || o.status === "rejected";
  const OP = m.admin.ordersPage;
  const commission = o.commission_taken ?? o.platform_commission ?? 0;
  const [waivedNow, setWaivedNow] = useState(0);
  const waived = (o.commission_waived ?? 0) || waivedNow;
  // **«ما استلمت العمولة»** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — بشروط المحرّك نفسِها: طلبٌ عاديٌّ مسلَّم، عمولتُه
  // فوق الصفر ولم تُمحَ، وانقبض نقداً بيد السائق. والمحرّكُ هو الحَكَم.
  const canWaive = useCanCall()(...WAIVE_ROUTE);
  const [waiving, setWaiving] = useState(false);
  // **وتصحيحُ جواب العمولة عند الاستلام** (قرارُ المالك ٢٠٢٦-١٢-٠٢).
  const canFixComm = useCanFixCommission(o.status, o.store_commission);
  const [fixingComm, setFixingComm] = useState(false);
  const waivable =
    canWaive &&
    o.status === "delivered" &&
    (o.kind ?? "standard") === "standard" &&
    (o.commission_taken ?? 0) > 0 &&
    waived === 0 &&
    (o.cash_due ?? 0) > 0;
  const stars = o.board?.platform_stars ?? 0;
  const F = H.flags;
  const flags: { k: string; label: string; v: "warning" | "danger" | "accent" | "violet" }[] = [
    ...(o.board?.transferred ? [{ k: "transferred", label: F.transferred, v: "accent" as const }] : []),
    ...((o.board?.cases ?? 0) > 0 ? [{ k: "cases", label: F.cases, v: "danger" as const }] : []),
    ...(o.board?.late ? [{ k: "late", label: F.late, v: "warning" as const }] : []),
    ...(waived > 0 ? [{ k: "waived", label: F.waived, v: "violet" as const }] : []),
  ];

  // ── «كيف مشى»: خطواتٌ بأوقاتها والمدّةِ من التي قبلها ──
  const lateAt = new Set<number>();
  (o.ops_stage_late ?? []).forEach((late, i) => {
    const at = o.ops_stage_times?.[i];
    if (late && at) lateAt.add(Date.parse(at));
  });
  const endLabel = OFFICE_STATUS[o.status] ?? STATUS_LABELS[o.status] ?? o.status;
  const steps = [
    { k: "order", label: C.stepOrder, at: o.created_at },
    { k: "accept", label: C.stepAccept, at: o.accepted_at },
    { k: "ready", label: C.stepReady, at: o.ready_at },
    { k: "pickup", label: C.stepPickup, at: o.picked_up_at },
    delivered
      ? { k: "deliver", label: C.stepDeliver, at: o.delivered_at ?? o.closed_at }
      : { k: "end", label: endLabel, at: o.closed_at },
  ].filter((s): s is { k: string; label: string; at: string } => !!s.at);

  // ── «المال» ──
  const pay = o.pay_merchant ?? 0;
  const cash = o.payment_method === "cash" || (o.cash_due ?? 0) > 0 ? (o.cash_due ?? 0) : 0;
  const office = Math.max(0, cash - pay);
  const money = o.board?.money;
  const payText =
    o.kind === "merchant_delivery" || payerOf(o) === "free"
      ? payerLabel(o)
      : o.wallet_paid > 0 && o.cash_due > 0
        ? C.payMixed.replace("{w}", fmtMoney(o.wallet_paid)).replace("{c}", fmtMoney(o.cash_due))
        : o.wallet_paid > 0 || o.payment_method === "wallet"
          ? C.payWallet
          : C.payCash;
  const sep = <span aria-hidden className="text-ink-muted"> · </span>;

  // ── «أرسل الفاتورة واتساب»: للزبون وحدَه، والنصُّ من المعجم بأرقام الطلب نفسِها ──
  const customerWaDigits = (o.customer_phone ?? "").replace(/[^0-9]/g, "");
  function sendInvoiceWa() {
    const W = C.waInvoice;
    const items = invoiceOrder(o.items ?? []);
    const lines = [
      W.head.replace("{name}", o.customer_name || "").replace("{n}", `#${o.number}`).replace("{store}", o.merchant_name || ""),
      ...items.map((it) =>
        W.itemLine
          .replace("{line}", invoiceLineText(it.name, it.qty, it.options))
          .replace("{price}", fmtMoney(it.unit_price * it.qty)),
      ),
      ...(items.length > 0 ? [W.subtotalLine.replace("{n}", fmtMoney(o.subtotal))] : []),
      W.feeLine.replace("{n}", fmtMoney(o.delivery_fee + (o.free_waived ?? 0))),
      ...((o.free_waived ?? 0) > 0 ? [W.freeLine.replace("{n}", fmtMoney(o.free_waived ?? 0))] : []),
      ...(o.discount > 0 ? [W.discountLine.replace("{n}", fmtMoney(o.discount))] : []),
      W.totalLine.replace("{n}", fmtMoney(o.total)),
      W.payLine.replace("{pay}", payerLabel(o)),
      W.thanks,
    ];
    const url = new URL("https://web.whatsapp.com/send");
    url.searchParams.set("phone", customerWaDigits);
    url.searchParams.set("text", lines.join("\n"));
    // **تبويبٌ واحدٌ باسمٍ ثابت** — كالتحويل للمتجر، فلا يتراكم واتساب ويب.
    window.open(url.toString(), "rahalgo-whatsapp");
  }

  return (
    // **بطاقةُ السجلّ بشكل بطاقة اللوحة الحيّة** (قرارُ المالك ٢٠٢٦-١١-٠٤) — نفسُ الصناديق (`Box`) ونفسُ
    // شبكة الأزرار. **وأقسامُ الصفّ على خطٍّ واحد**: ثمانيةُ صفوفٍ مشتركة بـ`subgrid`
    // (الرأس · الطريق · المتجر · الزبون · الفاتورة · كيف مشى · المال · الأزرار) — **وقسمٌ غائبٌ يبقى صفُّه فارغاً**
    // كي لا تنزاح الأقسامُ عن جاراتها.
    <li
      className={`row-span-8 grid grid-rows-subgrid gap-y-3 surface p-4 text-sm ${focused ? "ring-2 ring-accent" : ""}`}
    >
      {/* ── الرأس: الرقمُ والنوعُ والنهاية والنجوم والوسوم، ثمّ سطرُ السائق ── */}
      <div className="flex min-w-0 flex-col gap-2">
        <div className="flex w-full flex-wrap items-start justify-between gap-2">
          <span className="flex flex-wrap items-center gap-2">
            <OrderRef number={o.number} at={o.created_at} />
            <KindBadge o={o} />
          </span>
          <span className="flex flex-wrap items-center justify-end gap-1">
            {closed ? <EndBadge o={o} /> : <Badge variant="accent">{endLabel}</Badge>}
            {focused && <Badge variant="accent">{BOARD.focused}</Badge>}
            {stars > 0 && <Stars value={stars} size="sm" />}
            {flags.map((f) => (
              <Badge key={f.k} variant={f.v}>
                {f.label}
              </Badge>
            ))}
          </span>
        </div>
        {o.driver_name ? (
          <span className="flex w-full items-center gap-2 rounded-control bg-success-tint px-2 py-1.5">
            <IconMoto size={16} className="shrink-0 text-success" aria-hidden />
            <DriverLine
              name={o.driver_name}
              phone={o.driver_phone}
              seenAt={o.driver_seen_at}
              now={now}
              staleMin={staleMin}
              hideSeen={!!o.closed_at}
            />
          </span>
        ) : (
          <span className="flex w-full items-center gap-2 rounded-control bg-ink-faint px-2 py-1.5 text-sm text-ink-muted">
            <IconMoto size={16} className="shrink-0" aria-hidden />
            {C.noDriver}
          </span>
        )}
      </div>

      {/* ── الطريق ── */}
      <div className="min-w-0 rounded-control border border-line-soft bg-ink-faint p-3">
        <RouteLine o={o} />
        <DriveLine o={o} />
      </div>

      {/* ── المتجر ── والصفُّ حاضرٌ دائماً. */}
      <div className="min-w-0">
        {o.parts?.length ? (
          <PartsSection order={o} live compact />
        ) : o.wa_amanah ? (
          <AmanahPointsSection o={o} live />
        ) : hasPickupSection(o) ? (
          <StoreSection o={o} live />
        ) : null}
      </div>

      {/* ── الزبون ── والأمانةُ صندوقاها فوق، والصفُّ حاضرٌ فارغاً. */}
      <div className="min-w-0">
        {!o.wa_amanah && <CustomerSection o={o} live />}
      </div>

      {/* ── الفاتورة كاملةً بلا قصّ ── */}
      <div className="min-w-0">
        <Box look="plain" icon={<IconOrder size={14} />} title={C.invoiceBox}>
          <InvoiceList o={o} />
          {o.kind === "custom" && o.parcel_note && (
            <p className="text-xs">
              <span className="text-ink-muted">{C.parcel}: </span>
              {o.parcel_note}
            </p>
          )}
        </Box>
      </div>

      {/* ── كيف مشى ── الخطواتُ بأوقاتها، ومن أنهاه وليش، وإثباتُ التسليم. */}
      <div className="min-w-0">
        <Box look="plain" icon={<IconHourglass size={13} />} title={C.how}>
          {steps.length === 0 ? (
            <p className="text-xs text-ink-muted">—</p>
          ) : (
            <p className="flex flex-wrap items-center gap-y-0.5 text-xs leading-relaxed">
              {steps.map((st, i) => {
                const prev = i > 0 ? steps[i - 1] : null;
                const gap = prev ? (Date.parse(st.at) - Date.parse(prev.at)) / 1000 : null;
                const late = lateAt.has(Date.parse(st.at)) || (st.k === "deliver" && !!o.board?.late);
                return (
                  <span key={st.k} className={late ? "font-bold text-warning" : ""}>
                    {i > 0 && sep}
                    {st.label}{" "}
                    <span dir="ltr" className="tabular-nums">
                      {fmtTime(st.at)}
                    </span>
                    {gap != null && gap > 0 && <span className="text-ink-muted"> ({fmtSpan(gap)})</span>}
                    {late && ` ${F.late}`}
                  </span>
                );
              })}
            </p>
          )}
          {ended && (
            <div className="space-y-0.5 border-t border-line-soft pt-2 text-xs">
              <p>
                <span className="font-medium">{who}</span>
                {o.board?.ended_by_name && <span className="text-ink-muted"> — {o.board.ended_by_name}</span>}
              </p>
              {reason && (
                <p>
                  <span className="text-ink-muted">{H.reason}: </span>
                  {reason}
                </p>
              )}
              {o.fault && (
                <p>
                  <span className="text-ink-muted">{H.fault}: </span>
                  {FAULT_LABELS[o.fault] ?? o.fault}
                </p>
              )}
            </div>
          )}
          {goods && <div className="text-xs">{goods}</div>}
          {proof && (
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <span className="inline-flex items-center gap-1 text-ink-muted">
                <IconCamera size={13} />
                {OP.proof}
              </span>
              {proof}
            </div>
          )}
        </Box>
      </div>

      {/* ── المال ── عرضٌ لا حساب: أرقامُ الخادم كما هي (`DriverMoneyBox` نفسُه). */}
      <div className="min-w-0">
        <Box look="plain" icon={<IconOrder size={14} />} title={C.money}>
          <MoneyLine label={C.customer}>
            <Money value={o.total} small className={`font-bold ${muted ? "text-ink-muted line-through" : ""}`} />
            <span className="text-ink-muted"> {payText}</span>
          </MoneyLine>
          {(o.discount > 0 || (money?.offer_platform ?? 0) > 0 || (money?.offer_merchant ?? 0) > 0 || (o.free_waived ?? 0) > 0) && (
            <MoneyLine label={C.discounts}>
              {[
                o.discount > 0
                  ? `${C.discount} ${fmtMoney(o.discount)}${o.promo_code ? ` (${o.promo_code})` : ""}`
                  : "",
                (money?.offer_platform ?? 0) > 0 ? C.offerPlatform.replace("{n}", fmtMoney(money?.offer_platform ?? 0)) : "",
                (money?.offer_merchant ?? 0) > 0 ? C.offerMerchant.replace("{n}", fmtMoney(money?.offer_merchant ?? 0)) : "",
                (o.free_waived ?? 0) > 0 ? C.freeDelivery.replace("{n}", fmtMoney(o.free_waived ?? 0)) : "",
              ]
                .filter(Boolean)
                .join(m.common.listSeparator)}
            </MoneyLine>
          )}
          {(o.merchant_net ?? 0) > 0 || commission > 0 || waived > 0 ? (
            <MoneyLine label={C.merchant}>
              {(o.merchant_net ?? 0) > 0 && C.net.replace("{n}", fmtMoney(o.merchant_net ?? 0))}
              {(o.merchant_net ?? 0) > 0 && (commission > 0 || waived > 0) && sep}
              {waived > 0 ? (
                <span className="font-bold text-warning">{OP.cardCommissionWaived.replace("{n}", fmtMoney(waived))}</span>
              ) : (
                commission > 0 && OP.cardCommission.replace("{n}", fmtMoney(commission))
              )}
            </MoneyLine>
          ) : null}
          {((o.driver_fee ?? 0) > 0 || cash > 0) && (
            <MoneyLine label={C.driver}>
              {[
                (o.driver_fee ?? 0) > 0 ? C.driverFee.replace("{n}", fmtMoney(o.driver_fee ?? 0)) : "",
                cash > 0 ? C.driverCash.replace("{n}", fmtMoney(cash)) : "",
                pay > 0 ? C.driverPaid.replace("{n}", fmtMoney(pay)) : "",
                cash > 0 ? C.driverOffice.replace("{n}", fmtMoney(office)) : "",
              ]
                .filter(Boolean)
                .join(m.common.listSeparator)}
            </MoneyLine>
          )}
          {shamcashText(o.board) && (
            <MoneyLine label={SHAMCASH_LABEL}>
              <span className="font-bold">{shamcashText(o.board)}</span>
            </MoneyLine>
          )}
          {money && money.lines > 0 && (
            <MoneyLine label={C.split}>
              {C.rep.replace("{n}", fmtMoney(money.rep))}
              {sep}
              <span className="font-bold">{C.platform.replace("{n}", fmtMoney(money.platform))}</span>
            </MoneyLine>
          )}
        </Box>
      </div>

      {/* ── الأزرار ── بشبكة بطاقة اللوحة نفسِها: الأساسيُّ أوّلاً والهدّامُ آخراً (`order` في الشبكة). */}
      <div
        onClick={(e) => e.stopPropagation()}
        className="self-end grid grid-flow-row-dense grid-cols-2 sm:grid-cols-3 gap-2 border-t border-line-soft pt-3 [&>*:not(button)]:col-span-full [&>button:only-of-type]:col-span-full [&>button]:inline-flex [&>button]:min-h-11 [&>button]:w-full [&>button]:min-w-0 [&>button]:items-center [&>button]:justify-center [&>button]:gap-2 [&>button]:overflow-hidden [&>button]:!px-2 [&>button]:text-center [&>button[data-variant=primary]]:order-first [&>button[data-variant=danger]]:order-1 [&>button[data-variant=danger-outline]]:order-1"
      >
        <Button variant="secondary" onClick={onDetails}>
          <IconRoute size={14} />
          {H.detailsBtn}
        </Button>
        {!NO_INVOICE.has(o.status) && <InvoiceButton order={o} />}
        {/* **والدردشةُ من `actions`** (`OrderActions`) — كانت هنا أيضاً فظهر زرّان (المالك ٢٠٢٦-١١-٣٠). */}
        {!NO_INVOICE.has(o.status) && customerWaDigits !== "" && (
          <Button variant="secondary" onClick={sendInvoiceWa}>
            <IconWhatsApp size={14} />
            {C.sendInvoiceWa}
          </Button>
        )}
        {o.store_commission && o.store_commission.answer !== "not_asked" && (
          <span className="flex items-center gap-1 text-xs">
            <span className="text-ink-muted">{SC.title}:</span>
            <StoreCommissionBadge sc={o.store_commission} />
          </span>
        )}
        {canFixComm && (
          <Button variant="secondary" onClick={() => setFixingComm(true)}>
            {SC.fixBtn}
          </Button>
        )}
        {fixingComm && o.store_commission && (
          <FixCommissionDialog
            orderId={o.id}
            orderNumber={o.number}
            sc={o.store_commission}
            onClose={() => setFixingComm(false)}
            onDone={() => setFixingComm(false)}
          />
        )}
        {waivable && (
          <Button variant="secondary" onClick={() => setWaiving(true)}>
            {m.admin.cashOutstanding.waiveBtn}
          </Button>
        )}
        {actions}
        {waiving && (
          <WaiveCommissionDialog
            orderId={o.id}
            orderNumber={o.number}
            commission={o.commission_taken ?? 0}
            onClose={() => setWaiving(false)}
            onDone={(amount) => {
              setWaiving(false);
              setWaivedNow(amount);
            }}
          />
        )}
      </div>
    </li>
  );
}
function MoneyLine({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <p className="flex flex-wrap items-baseline gap-x-1.5 text-xs">
      <span className="shrink-0 font-medium">{label}:</span>
      <span className="min-w-0">{children}</span>
    </p>
  );
}

// ---------- تفاصيل الطلب ----------

/**
 * أزرارُ الفعل على البطاقة — لا خلف «التفاصيل».
 *
 * كانت كلُّ حركةٍ تكلّف: فتحُ النافذة ← انتظارُ تحميلها ← الفعل ← الإغلاق ←
 * **البحث عن موضعك في القائمة من جديد**. وفي ساعة ذروةٍ فيها عشرون طلباً هذه
 * عشرون رحلةَ ذهابٍ وإياب — والنافذةُ تُخفي بقيّة الطلبات وهي مفتوحة، فيعمل
 * الموظّف أعمى عمّا يجري.
 *
 * **والهدّامةُ لا تُنفَّذ بضغطةٍ واحدة**: رفضٌ أو إلغاءٌ في صفٍّ مزدحم يُتلف
 * طلبَ زبونٍ بإصبعٍ زلّ. فتُطلب ضغطةٌ ثانية تؤكّد — **تأكيدٌ في مكانه أخفُّ من
 * نافذةٍ تُفتح وتُغلق**، وأصدقُ من ثقةٍ في دقّة الإصبع.
 *
 * **وإسنادُ السائق يبقى في التفاصيل**: يحتاج قائمةَ اختيارٍ لا زرّاً.
 */
function OrderActions({
  o,
  onChanged,
  selfManage,
  isAdmin,
  assignAfterMin,
  onShift,
  now,
  requirePhoto,
  codeRequired,
  onEnd,
}: {
  o: OrderRow;
  onChanged: () => void;
  /** **«إنهاء الطلب» بالطريق** — يفتح لوحةَ «الطلب مع السائق» على البطاقة. */
  onEnd?: () => void;
  /**
   * **إعدادا التسليم من `GET /orders/board`** (تدقيقُ ٢٠٢٦-١٠-٢٧) — كانا من `/settings` فيُردّ ٤٠٣
   * لمن لا يملك قراءتها ويُفترض «صورةٌ مُلزَمة، بلا كود».
   */
  requirePhoto: boolean;
  codeRequired: boolean;
  /** **ساعةُ الشاشة** — فتظهر مهلةُ الإسناد بلا حدث (المشكلة ١٨). */
  now: number;
  /** حين تكون `false` تُدير المنصةُ الطلبات وتُرسلها للمتجر على واتساب */
  selfManage: boolean;
  /** الأدمن فوق القاعدة — تجاوزُ المالك، وهو مُسجَّل */
  isAdmin: boolean;
  /** كم دقيقةً ينتظر الطابورُ قبل أن يظهر الإسنادُ اليدويّ */
  assignAfterMin: number;
  /** كم سائقاً في الدوام — **و`null` مجهولٌ لا صفر** */
  onShift: number | null;
}) {
  // **و«إذن تسليم بلا صورة» حين تُلزَم الصورةُ أو الكود** (المالك ٢٠٢٦-١٠-٢٢؛ تدقيقُ ٢٠٢٦-١٠-٢٧) —
  // الإذنُ يمحو الكودَ أيضاً، **وهو المخرجُ الوحيدُ بعد خمسِ محاولاتٍ خاطئة.**
  /** **كودُ التسليم يُعرض بضغطة** — لمن يملك التدخّل، يقرؤه للسائق بعد التحقّق من الزبون. */
  const [code, setCode] = useState<string | null>(null);
  const [codeBusy, setCodeBusy] = useState(false);
  async function showCode() {
    setCodeBusy(true);
    setErr("");
    try {
      const r = await api<{ delivery_code?: string | null }>(`/api/v1/admin/orders/${o.id}`);
      setCode(r.delivery_code ?? "");
    } catch (e) {
      setErr(e instanceof ApiError ? translateKey(e.body.message_key) : m.errors.internal);
    } finally {
      setCodeBusy(false);
    }
  }
  const [busy, setBusy] = useState("");
  /** خبرٌ يُقال بعد فعلٍ نجح — **وكم صُحِّح** في إعادة الحساب. */
  const [notice, setNotice] = useState("");
  /** الفعلُ الهدّام المفتوح الآن — يُطلب سببُه قبل تنفيذه */
  const [asking, setAsking] = useState("");
  /**
   * **من يتحمّل نصيبَ المندوب مع الاسترجاع** (قرارُ المالك ٢٠٢٦-١٠-١٦) — المندوبُ يبقى بعمولته،
   * **والمنصّةُ افتراضاً**، أو دينٌ على المتجر أو السائق. مرآةُ `orders.RepShare*`.
   */
  const [repShare, setRepShare] = useState<RepShare>("platform");
  /** نافذةُ التحويل إلى متجرٍ آخر — القاعدةُ الاحتياطية. */
  const [transferring, setTransferring] = useState(false);
  /** تنبيهُ «لا سائقَ في الدوام» — يُقال قبل التحويل لا بعده. */
  const [noDriverWarn, setNoDriverWarn] = useState(false);
  /** قائمةُ السائقين مفتوحةٌ للإسناد اليدوي */
  // **وأزرارُ هذه البطاقة تُبوَّب بالقدرة** — **والفعلُ الماليُّ فيها
  // ليس من عمل العمليّات** (بندُ المالك ٨).
  const { can } = useAuth();
  /**
   * **دردشةُ الطلب وهو ماشي** (المالك ٢٠٢٦-١١-١٨: «وقت الطلب لسا عم يمشي مافي زر دردشة») — كانت
   * بكرت السجلّ وحده، **والخلافُ يُحكَم وقتَه لا بعده.**
   */
  const [chatOpen, setChatOpen] = useState(false);
  /** **نافذةُ الإسناد اليدويّ** — بالقرب وبتأكيدٍ وسبب (`AssignDialog`). */
  const [assigning, setAssigning] = useState(false);
  /**
   * **«أرسلها مع سائق آخر»** — طارئٌ بعد الاستلام يبقى لقرار المكتب (المشكلة ٢٦).
   */
  const [releasing, setReleasing] = useState(false);
  const [swapping, setSwapping] = useState(false);
  /** سببُ الفعل المفتوح — يُكتب قبل أن يُنفَّذ */
  const [reason, setReason] = useState("");
  const [err, setErr] = useState("");
  // **إذنُ استثناء إثبات التسليم — بيدِ العمليّات لا السائق** (٢٠٢٦-٠٩-٢٧).
  const [proofExcepting, setProofExcepting] = useState(false);
  /**
   * **«تصحيح: الطلب انلغى»** (قرارُ المالك ٢٠٢٦-١٠-٢٨) — السائقُ ضغط «تم التسليم» خطأً والطلبُ
   * أُلغي فعلاً. للأدمن وحدَه، بسببٍ إلزاميّ، **والخادمُ يقرّر المالَ كلَّه** (`orders/undeliver.go`).
   */
  const [undelivering, setUndelivering] = useState(false);
  /**
   * **«من متجر غير تابع لنا»** (قرارُ المالك ٢٠٢٦-١٠-٢٩) — طلبٌ عاديٌّ نقديٌّ يُقلب مشتريات،
   * بسببٍ إلزاميّ، **والخادمُ يحرس الشروطَ والمال** (`orders/external_store.go`).
   */
  const [extStoring, setExtStoring] = useState(false);
  const [extName, setExtName] = useState("");
  const [extPhone, setExtPhone] = useState("");
  const [extAddress, setExtAddress] = useState("");
  const [extPoint, setExtPoint] = useState<{ lat: number; lng: number } | null>(null);
  const [extMap, setExtMap] = useState(false);
  /**
   * **«تعديل الطلب»** (قرارُ المالك ٢٠٢٦-١١-٠٣) — الطلبُ العاديُّ لحتّى التسليم: كمّيّةٌ وحذفٌ
   * وإضافةٌ وسعر، بسببٍ إجباريّ ومعاينةٍ يحسبها الخادم. انظر `OrderEditor.tsx`.
   */
  const [editing, setEditing] = useState(false);
  const [feeEditing, setFeeEditing] = useState(false);
  /** **«عدّل ثمن الطلب» لطلب الواتساب** (قرارُ المالك ٢٠٢٦-١١-١٨). */
  const [goodsEditing, setGoodsEditing] = useState(false);
  /**
   * **تعديلُ عرض الطلب الخاصّ** — نموذجٌ يُملأ، ثمّ مراجعةٌ تُؤكَّد قبل الإرسال.
   *
   * **خطوتان لا واحدة** (قرارٌ ٣): يفتح الزرُّ النموذجَ فتُملأ الأرقام،
   * ثمّ تُعرض المراجعةُ فيُقرأ ما سيقع قبل أن يقع.
   */
  const [overriding, setOverriding] = useState(false);
  const [confirmingOverride, setConfirmingOverride] = useState(false);
  const [overrideGoods, setOverrideGoods] = useState("");
  /** **عملةُ ثمن البضاعة في التعديل** — تبدأ بعملتها الحاليّة (٢٠٢٦-١١-٠٩). */
  const [overrideCur, setOverrideCur] = useState<"SYP" | "USD">("SYP");
  const [overrideFee, setOverrideFee] = useState("");

  /**
   * **وجوابُ التدقيق يُعرض** — (قِيس ٢٠٢٦-٠٩-٠٢).
   *
   * **والمحرّكُ يقيس الفرقَ ويرسله**، مكتوبٌ في شيفرته نصّاً:
   * «الفرقُ يُقاس قبلَ وبعد — **فيُقال للمالك كم صُحِّح**، ولا
   * يُقال *تمّ* عن نداءٍ لم يُغيّر شيئاً».
   *
   * **وكانت اللوحةُ ترميه.** فيضغط المالكُ زرّاً يمسّ المال
   * **فلا يُقال له شيء** — لا كم صُحِّح ولا أنّ شيئاً وقع.
   * (قولُه ٢٠٢٦-٠٩-٠٢: «**أصلاً أعد حساب التسوية لم أفهمه**».)
   */
  const [note, setNote] = useState("");

  // **ما تملكه العملياتُ بعد حساب الوضع** — لا الخريطةُ الخام.
  const next = opsNext(
    o.status,
    selfManage,
    o.driver_name !== null,
    isAdmin,
    o.kind,
  );

  /**
   * أمضت المهلةُ في الطابور بلا التقاط؟
   *
   * **ويُقاس من `dispatched_at` لا من `created_at`**: طلبٌ قُبل بعد ربع ساعةٍ
   * من إنشائه لم ينتظر سائقاً تلك الربعَ — **وقياسٌ من أوّل الطلب يُظهر
   * الزرَّ قبل أن يبدأ الانتظار أصلاً.**
   */
  // **والمهلةُ تسري على المالك كما تسري على موظّفه.**
  //
  // كان `isAdmin` يتخطّاها — **وزرٌّ متاحٌ دائماً يُستعمل دائماً**، فيصير
  // الإسنادُ اليدويُّ هو الأصلَ وترتيبُ السائقين زينة. وهي علّةُ `G-09` نفسُها
  // التي أُصلحت للعمليات **وبقيت للمالك**، وهو أكثرُ من يفتح اللوحة.
  //
  // **والاحتياطُ يبقى**: المهلةُ في الإعدادات — من أرادها دقيقةً جعلها دقيقة.
  //
  // **وفي «التحضير» من إرساله إلى المتجر** (المشكلة ٣٥) — لا `dispatched_at` له
  // بعد، فكان الزرُّ لا يظهر أبداً. **ومع ساعة الشاشة** لا لحظةِ الرسم وحدَها.
  const waitingSince = o.dispatched_at ?? o.sent_to_merchant_at ?? o.created_at;
  const assignReady =
    !!waitingSince &&
    now - new Date(waitingSince).getTime() >= assignAfterMin * 60_000;

  // **الإسنادُ اليدوي مخرجٌ لا طريق.** السائقون يلتقطون من الطابور بأنفسهم
  // (تطبيق :3005)، وهذا لمن لم يلتقطه أحد. ولذلك يُجلب السائقون **عند فتح
  // القائمة** لا مع كل بطاقة: عشرون بطاقةً تعني عشرين نداءً لقائمةٍ واحدة.
  //
  // ولا يُعرض إلا **من هو على الدوام**: إسنادُ طلبٍ إلى منصرفٍ يُخفيه عن
  // الطابور ولا يوصله أحد.
  // ══════════════════════════════════════════════════════════════════
  // **والأفعالُ التشغيليّةُ بقدرتها لا بحالِ الطلب وحدَه** (٢٠٢٦-٠٩-١٣)
  // ══════════════════════════════════════════════════════════════════
  //
  // **وشرطُ المالك (بندُ ٨): الماليّةُ تقرأ الطلبَ لسياقه الماليّ
  // ولا ترى «تعيينَ سائق» ولا «إعادةَ إسناد» ولا تبديلَ حال.**
  //
  // **وقِيس ٢٠٢٦-٠٩-١٣**: كان `canAssign` حالَ الطلب وحدَه —
  // **فرأت الماليّةُ الزرَّ ولا تملك `orders.intervene`.**
  const canIntervene = can("orders.intervene");
  const canAssign =
    canIntervene &&
    (o.status === "preparing" || o.status === "dispatching") &&
    !o.driver_name;
  /** **سائقٌ قَبِل ولم يستلم بعد** — هنا «بدّل السائق» يفكّه ويفتح الإسناد. */
  const beforePickup = o.status === "assigned" || o.status === "at_pickup";

  // **ما يُرسَل باسم المنصة يُقرأ قبل أن يُرسَل.** والنصُّ والرابطُ من الخادم
  // لا من هنا: لو رُكّبا في الواجهة لأمكن أن يفترقا عمّا يصل المتجر، ولا
  // يكتشفه أحدٌ حتى يشتكي متجر.
  /**
   * **التحويلُ إلى المتجر — ضغطةٌ واحدة.**
   *
   * كانت ضغطتين: معاينةٌ ثم فتحُ واتساب. **وحجّةُ المعاينة أن ما يُرسَل باسم
   * المنصة يُقرأ قبل أن يُرسَل — وواتسابُ يعرضه في صندوق الكتابة قبل الإرسال.**
   * فكانت شاشتُنا **ثالثةَ موضعٍ يعرض النصَّ نفسه**، وخطوةً تُضغط بلا خبرٍ جديد.
   *
   * **والنافذةُ تُفتح فارغةً قبل الشبكة ثم تُوجَّه.**
   *
   * المتصفّحُ يمنع فتحَ نافذةٍ لا تنشأ عن ضغطةٍ مباشرة، و`await` قبل الفتح
   * يقطع هذا النسب فتُحجب. فتُفتح فارغةً في اللحظة نفسها — **وهي ابنةُ
   * الضغطة** — ثم يُنقل عنوانُها حين يصل الرابط.
   */
  /**
   * **ولا يُحوَّل طلبٌ ولا سائقَ في الدوام قبل أن يُقال ذلك.**
   *
   * التحويلُ يُبلّغ المطعمَ **فيبدأ الطبخ**، ثمّ ينزل الطلبُ إلى من يحمله.
   * فإن لم يكن أحدٌ **طُبخ طعامٌ لا حاملَ له** — ويبرد بينما تنتظر العملياتُ
   * سائقاً لا يأتي، **ويدفع المتجرُ والزبونُ ثمنَ خبرٍ لم يُقل.**
   *
   * **ولا يُمنع**: قد يفتح سائقٌ دوامَه بعد دقيقة، **والمنعُ يقرّر عن المالك ما
   * لا يعرفه.** يُقال له الرقمُ ويقرّر هو. (قرارُ المالك ٢٠٢٦-٠٨-٠٣)
   */
  function askThenForward() {
    if (onShift === 0) {
      setNoDriverWarn(true);
      return;
    }
    void forwardToMerchant();
  }

  // **تحويلٌ بلا واتساب** (قرارُ المالك ٢٠٢٦-١٠-٢٦) — المكتبُ أبلغ المتجرَ بنفسه، فيُوسَم ويُطلب سائق.
  // **بضغطةٍ واحدةٍ بلا سؤال** (المالك ٢٠٢٦-١٠-٢٦: «الرسالة كلها ما تلزم، ضغطنا حوّل يتحوّل»).
  async function forwardManual() {
    setErr("");
    setBusy("wa");
    try {
      await api(`/api/v1/admin/orders/${o.id}/whatsapp`, {
        method: "POST",
        body: JSON.stringify({ channel: "manual" }),
      });
      onChanged();
    } catch (e) {
      setErr(e instanceof ApiError ? translateKey(e.body.message_key) : m.errors.internal);
    } finally {
      setBusy("");
    }
  }

  async function forwardToMerchant() {
    setNoDriverWarn(false);
    setErr("");
    // **وتبويبٌ واحدٌ باسمٍ ثابت** — يُعاد استعمالُه فلا يُفتح واتساب ويب جديدٌ مع كلّ طلب.
    const win = window.open("", "rahalgo-whatsapp");
    setBusy("wa");
    try {
      const msg = await api<MerchantMessage>(
        `/api/v1/admin/orders/${o.id}/message`,
      );
      if (!msg.wa_link) {
        win?.close();
        setErr(m.admin.ordersPage.noWhatsApp);
        return;
      }
      if (win) win.location.href = toWhatsAppWeb(msg.wa_link);
      // **الوسمُ يقع ولو حُجبت النافذة**: الموظّفُ يفتحها بنفسه، **والطلبُ
      // لا يبقى معلّقاً لأن متصفّحاً تشدّد.**
      await api(`/api/v1/admin/orders/${o.id}/whatsapp`, {
        method: "POST",
        body: JSON.stringify({ channel: "whatsapp" }),
      });
      if (!win) setErr(m.admin.ordersPage.popupBlocked);
      onChanged();
    } catch (e) {
      win?.close();
      setErr(
        e instanceof ApiError
          ? translateKey(e.body.message_key)
          : m.errors.internal,
      );
    } finally {
      setBusy("");
    }
  }

  // ══════════════════════════════════════════════════════════════════
  // **إذنُ استثناءِ إثبات التسليم — كاميرا معطّلةٌ فيأذن العملياتُ بلا صورة**
  // ══════════════════════════════════════════════════════════════════
  //
  // **والسائقُ لا يأذن لنفسه** (قرارُ المالك G، ٢٠٢٦-٠٩-٢٧): سببٌ إلزاميّ،
  // وخطوةُ تحقّقٍ مركزيّةٌ يلتقطها `StepUpGate`، وتدقيقٌ دائمٌ في الخادم،
  // **وإعادةُ النداء آمنة** — الخادمُ هو الحَكَم (`proof-exception`).
  async function authorizeProofException() {
    // **والسببُ الفارغُ يُقال** (المشكلة ٣٣) — كانت الضغطةُ لا تفعل شيئاً بلا كلمة.
    if (reason.trim() === "") {
      setErr(BOARD.reasonMissing);
      return;
    }
    setBusy("proof");
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${o.id}/proof-exception`, {
        method: "POST",
        body: JSON.stringify({ reason: reason.trim() }),
      });
      setProofExcepting(false);
      setReason("");
      onChanged();
    } catch (e) {
      setErr(
        e instanceof ApiError
          ? translateKey(e.body.message_key)
          : m.errors.internal,
      );
    } finally {
      setBusy("");
    }
  }

  // ══════════════════════════════════════════════════════════════════
  // **تعديلُ عرض الطلب الخاصّ — تصحيحُ ما وثّقه السائق**
  // ══════════════════════════════════════════════════════════════════
  //
  // **والخادمُ هو الحَكَم**: صعوداً ونزولاً حتّى التسليم (قرارُ المالك ٢٠٢٦-١٠-١٥)،
  // **والزيادةُ بعد الاستلام تنتظر تأكيدَ الزبون.** فلا تحسب الشاشةُ المالَ،
  // إنّما تعرض ما سيقع وتُظهر ما ردّه الخادم.
  async function submitOverride() {
    const g = Number(overrideGoods);
    const f = Number(overrideFee);
    if (!Number.isFinite(g) || !Number.isFinite(f) || reason.trim() === "")
      return;
    setBusy("override");
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${o.id}/custom-quote`, {
        method: "POST",
        body: JSON.stringify({
          // **الدولارُ يقبل كسراً (سنتَين) والليرةُ صحيحة** — والخادمُ يحكم بالحدّ.
          goods_amount: overrideCur === "USD" ? Math.round(g * 100) / 100 : Math.round(g),
          fee: Math.round(f),
          reason: reason.trim(),
          goods_currency: overrideCur,
        }),
      });
      setConfirmingOverride(false);
      setOverriding(false);
      setOverrideGoods("");
      setOverrideFee("");
      setReason("");
      onChanged();
    } catch (e) {
      setErr(
        e instanceof ApiError
          ? translateKey(e.body.message_key)
          : m.errors.internal,
      );
    } finally {
      setBusy("");
    }
  }

  async function submitExtStore() {
    if (reason.trim() === "") {
      setErr(BOARD.reasonMissing);
      return;
    }
    if (extName.trim() === "") {
      setErr(m.admin.ordersPage.extStoreNameMissing);
      return;
    }
    setBusy("ext-store");
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${o.id}/external-store`, {
        method: "POST",
        body: JSON.stringify({
          reason: reason.trim(),
          store_name: extName.trim(),
          store_phone: extPhone.trim() || undefined,
          store_address: extAddress.trim() || undefined,
          lat: extPoint?.lat,
          lng: extPoint?.lng,
        }),
      });
      setExtStoring(false);
      setExtName("");
      setExtPhone("");
      setExtAddress("");
      setExtPoint(null);
      setExtMap(false);
      setReason("");
      setNotice(m.admin.ordersPage.extStoreDone);
      onChanged();
    } catch (e) {
      setErr(
        e instanceof ApiError
          ? translateKey(e.body.message_key)
          : m.errors.internal,
      );
    } finally {
      setBusy("");
    }
  }

  async function submitUndeliver() {
    if (reason.trim() === "") {
      setErr(BOARD.reasonMissing);
      return;
    }
    setBusy("undeliver");
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${o.id}/undeliver`, {
        method: "POST",
        body: JSON.stringify({ reason: reason.trim() }),
      });
      setUndelivering(false);
      setReason("");
      setNotice(m.admin.ordersPage.undeliverDone);
      onChanged();
    } catch (e) {
      setErr(
        e instanceof ApiError
          ? translateKey(e.body.message_key)
          : m.errors.internal,
      );
    } finally {
      setBusy("");
    }
  }

  async function go(to: string, note: string) {
    // **وما يلزمه سببٌ لا يُرسَل بلا سبب** (المشكلة ٣٣) — يُقال لا يُبتلع.
    if ((DESTRUCTIVE.has(to) || releasing) && note.trim() === "") {
      setErr(BOARD.reasonMissing);
      return;
    }
    setBusy(to);
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${o.id}/transition`, {
        method: "POST",
        body: JSON.stringify(
          to === "refunded" ? { to, note, rep_share: repShare } : { to, note },
        ),
      });
      setAsking("");
      setRepShare("platform");
      setReleasing(false);
      setReason("");
      onChanged();
    } catch (e) {
      setErr(
        e instanceof ApiError
          ? translateKey(e.body.message_key)
          : m.errors.internal,
      );
    } finally {
      setBusy("");
    }
  }

  // **السببُ بدل الضغطتين العمياوين.**
  //
  // كانت الضغطةُ الثانية تحرس من الإصبع الزالّ وحده. والسببُ يحرس منه **ويُبقي
  // أثراً**: هو ما يُقال للزبون، وما يُقاس به متجرٌ يُكثر الرفض أو موظّفٌ يُكثر
  // الإلغاء. **وطلبٌ يُلغى بلا كلمة يترك الجميع يخمّنون.**

  if (proofExcepting) {
    return (
      <div className="w-full space-y-2" onClick={(e) => e.stopPropagation()}>
        <p className="text-xs font-medium">
          {m.admin.ordersPage.proofExceptionTitle}
        </p>
        <p className="text-xs text-ink-muted">
          {m.admin.ordersPage.proofExceptionHint}
        </p>
        <Input
          placeholder={m.admin.ordersPage.proofExceptionReason}
          value={reason}
          onChange={(e) => setReason(e.target.value)}
        />
        {err && <p className="text-xs text-danger">{err}</p>}
        <FormActions
          busy={busy !== ""}
          onSave={() => void authorizeProofException()}
          onCancel={() => {
            setProofExcepting(false);
            setErr("");
          }}
          saveLabel={m.common.confirm}
        />
      </div>
    );
  }

  if (extStoring) {
    return (
      <div className="w-full space-y-2" onClick={(e) => e.stopPropagation()}>
        <p className="text-xs font-medium text-danger">
          {m.admin.ordersPage.extStoreTitle}
        </p>
        <p className="text-xs text-ink-muted">
          {m.admin.ordersPage.extStoreHint}
        </p>
        <Input
          id={`ext-store-name-${o.id}`}
          autoFocus
          maxLength={80}
          value={extName}
          onChange={(e) => {
            setExtName(e.target.value);
            setErr("");
          }}
          placeholder={m.admin.ordersPage.extStoreName}
        />
        <Input
          id={`ext-store-phone-${o.id}`}
          type="tel"
          inputMode="tel"
          dir="ltr"
          maxLength={32}
          value={extPhone}
          onChange={(e) => setExtPhone(e.target.value)}
          placeholder={m.admin.ordersPage.extStorePhone}
        />
        <Input
          id={`ext-store-address-${o.id}`}
          maxLength={200}
          value={extAddress}
          onChange={(e) => setExtAddress(e.target.value)}
          placeholder={m.admin.ordersPage.extStoreAddress}
        />
        {extMap ? (
          <div className="space-y-1">
            <p className="text-xs text-ink-muted">{m.admin.ordersPage.extStorePointHint}</p>
            <ExtPickMap
              lat={extPoint?.lat ?? null}
              lng={extPoint?.lng ?? null}
              onPick={(la, ln) => setExtPoint({ lat: la, lng: ln })}
              height="h-52"
              api={<T,>(path: string) => api<T>(path)}
            />
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setExtMap(false);
                setExtPoint(null);
              }}
            >
              {m.admin.ordersPage.extStorePointClear}
            </Button>
          </div>
        ) : (
          <Button variant="secondary" size="sm" onClick={() => setExtMap(true)}>
            {m.admin.ordersPage.extStorePointAdd}
          </Button>
        )}
        <Textarea
          id={`ext-store-${o.id}`}
          autoGrow
          rows={2}
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
            setErr("");
          }}
          placeholder={m.admin.ordersPage.extStoreReason}
        />
        {err && <p className="text-xs text-danger">{err}</p>}
        <FormActions
          busy={busy !== ""}
          onSave={() => void submitExtStore()}
          onCancel={() => {
            setExtStoring(false);
            setExtMap(false);
            setExtPoint(null);
            setReason("");
            setErr("");
          }}
          saveLabel={m.admin.ordersPage.extStoreConfirm}
          tone="danger"
        />
      </div>
    );
  }

  if (undelivering) {
    return (
      <div className="w-full space-y-2" onClick={(e) => e.stopPropagation()}>
        <p className="text-xs font-medium text-danger">
          {m.admin.ordersPage.undeliverTitle}
        </p>
        <p className="text-xs text-ink-muted">
          {m.admin.ordersPage.undeliverHint}
        </p>
        <Textarea
          id={`undeliver-${o.id}`}
          autoFocus
          autoGrow
          rows={2}
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
            setErr("");
          }}
          placeholder={m.admin.ordersPage.undeliverReason}
        />
        {err && <p className="text-xs text-danger">{err}</p>}
        <FormActions
          busy={busy !== ""}
          onSave={() => void submitUndeliver()}
          onCancel={() => {
            setUndelivering(false);
            setReason("");
            setErr("");
          }}
          saveLabel={m.admin.ordersPage.undeliverConfirm}
          tone="danger"
        />
      </div>
    );
  }

  // **التحويلُ في مكوّنه** — مرشّحون مرتّبون ثمّ مقابلُ كلِّ صنف
  // (قرارُ المالك ٢٠٢٦-١٠-٠٣). انظر `TransferPanel.tsx`.
  if (transferring) {
    return (
      <TransferPanel
        orderId={o.id}
        onDone={() => {
          setTransferring(false);
          onChanged();
        }}
        onClose={() => setTransferring(false)}
      />
    );
  }

  if (asking) {
    // **والنافذةُ نفسُها تخدم التوقيع** — سبباً إلزامياً في الحالين.
    //
    // **ونصُّها يختلف**: الإلغاءُ يسأل «لماذا ألغيت»، والتدخّلُ يقول **«تُسجَّل
    // باسمك أنّ المنصة أعلنتها — لا أنّ السائق قالها»**. ونصٌّ واحدٌ لمعنيين
    // يجعل من يوقّع لا يعرف ما وقّع عليه.
    return (
      <div className="w-full space-y-2" onClick={(e) => e.stopPropagation()}>
        <p className="text-xs font-medium text-danger">
          {m.admin.ordersPage.reasonTitle.replace(
            "{action}",
            ACTION_LABELS[asking] ?? asking,
          )}
        </p>
        <Input
          id={`reason-${o.id}`}
          autoFocus
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
            setErr("");
          }}
          placeholder={m.admin.ordersPage.reasonPlaceholder}
        />
        <p className="text-xs text-ink-muted">
          {m.admin.ordersPage.reasonHint}
        </p>
        {asking === "refunded" && (
          <fieldset className="space-y-2">
            <legend className="mb-1 text-xs font-medium text-ink">
              {REP_SHARE_T.label}
            </legend>
            <p className="text-xs text-ink-muted">{REP_SHARE_T.hint}</p>
            {REP_SHARES.map((v) => (
              <div key={v} className="space-y-0.5">
                <Radio
                  id={`refund-rep-${o.id}-${v}`}
                  name={`refund-rep-${o.id}`}
                  checked={repShare === v}
                  onChange={() => {
                    setRepShare(v);
                    setErr("");
                  }}
                  label={REP_SHARE_T.options[v]}
                />
                <p className="ps-7 text-xs text-ink-muted">
                  {REP_SHARE_T.hints[v]}
                </p>
              </div>
            ))}
          </fieldset>
        )}
        {err && <p className="text-xs text-danger">{err}</p>}
        <FormActions
          busy={busy !== ""}
          onSave={() => void go(asking, reason.trim())}
          onCancel={() => {
            setAsking("");
            setReason("");
            setRepShare("platform");
            setErr("");
          }}
          saveLabel={m.admin.ordersPage.confirm}
          tone="danger"
        />
      </div>
    );
  }

  // **طارئٌ بعد الاستلام — المكتبُ يرسل الطلبَ لسائقٍ آخر بقراره** (المشكلة ٢٦).
  // **وقبل الاستلام «بدّل السائق»** (طلبُ المالك ٢٠٢٦-١١-٠٩) نافذةُ الإسناد نفسُها (`swapFrom`).
  if (releasing) {
    return (
      <div className="w-full space-y-2" onClick={(e) => e.stopPropagation()}>
        <p className="text-xs font-medium text-danger">{BOARD.release.title}</p>
        <p className="text-xs text-ink-muted">{BOARD.release.hint}</p>
        <Input
          id={`release-${o.id}`}
          autoFocus
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
            setErr("");
          }}
          placeholder={BOARD.release.reason}
        />
        {err && <p className="text-xs text-danger">{err}</p>}
        <FormActions
          busy={busy !== ""}
          onSave={() => void go("dispatching", reason.trim())}
          onCancel={() => {
            setReleasing(false);
            setReason("");
            setErr("");
          }}
          saveLabel={BOARD.release.send}
          tone="danger"
        />
      </div>
    );
  }

  // **ومراجعةٌ واحدةٌ قبل الإرسال** — تُقرأ فيها الأرقامُ ونتائجُها.
  if (confirmingOverride) {
    // **الدولارُ لا يدخل مجموعَ الليرة أبداً**: المجموعُ هنا ليرةٌ وحدَها (الأجرةُ + بضاعةُ الليرة).
    const curUsd = o.custom_goods_usd ?? null;
    const newUsd = overrideCur === "USD";
    const curGoods = o.custom_goods_amount ?? 0;
    const curFee = o.custom_fee ?? 0;
    const curTotal = curGoods + curFee;
    const newGoodsRaw = newUsd
      ? Math.round((Number(overrideGoods) || 0) * 100)
      : Math.round(Number(overrideGoods) || 0);
    const newGoods = newUsd ? 0 : newGoodsRaw;
    const newFee = Math.round(Number(overrideFee) || 0);
    const newTotal = newGoods + newFee;
    const goodsChanged =
      curUsd != null !== newUsd || (newUsd ? newGoodsRaw !== curUsd : newGoodsRaw !== curGoods);
    const confirmed = o.quote_confirmed_at != null;
    const confirmedTotal = o.quote_confirmed_total ?? 0;
    // **ويُلغى التأكيدُ إن زاد المبلغُ عمّا أكّده الزبون، أو تبدّلت أرقامُه
    //  دون أن يتغيّر إجماليُّه** — والخادمُ يفعلها، وهذا نذيرُها.
    const invalidate =
      confirmed &&
      (newTotal > confirmedTotal ||
        (newTotal === confirmedTotal &&
          (goodsChanged || newFee !== curFee)));
    const reserved = (o.custom_reserved_amount ?? 0) > 0;
    return (
      <div className="w-full space-y-2" onClick={(e) => e.stopPropagation()}>
        <p className="text-xs font-medium">
          {m.admin.ordersPage.overrideConfirmTitle}
        </p>
        <div className="space-y-1 text-sm">
          <div className="flex items-center justify-between gap-2">
            <span className="text-ink-muted">
              {m.admin.ordersPage.overrideGoodsLabel}
            </span>
            <span className="flex items-center gap-1.5">
              {curUsd != null ? <span dir="ltr">{fmtUsd(curUsd)}</span> : <Money value={curGoods} small />}
              <span aria-hidden>←</span>
              {newUsd ? <span dir="ltr">{fmtUsd(newGoodsRaw)}</span> : <Money value={newGoods} small />}
            </span>
          </div>
          <div className="flex items-center justify-between gap-2">
            <span className="text-ink-muted">
              {m.admin.ordersPage.overrideFeeLabel}
            </span>
            <span className="flex items-center gap-1.5">
              <Money value={curFee} small />
              <span aria-hidden>←</span>
              <Money value={newFee} small />
            </span>
          </div>
          <div className="flex items-center justify-between gap-2 border-t border-line-soft pt-1 font-bold">
            <span>{m.admin.ordersPage.overrideTotalLabel}</span>
            <span className="flex items-center gap-1.5">
              <Money value={curTotal} small />
              <span aria-hidden>←</span>
              <Money value={newTotal} small />
            </span>
          </div>
          <div className="flex items-start justify-between gap-2 pt-1">
            <span className="shrink-0 text-ink-muted">
              {m.admin.ordersPage.overrideReasonLabel}
            </span>
            <span className="text-end">{reason.trim()}</span>
          </div>
        </div>
        {invalidate && (
          <p className="text-xs text-warning">
            {m.admin.ordersPage.overrideInvalidateWarn}
          </p>
        )}
        {reserved &&
          (invalidate ? (
            <p className="text-xs text-warning">
              {m.admin.ordersPage.overrideReleaseWarn}
            </p>
          ) : newTotal < curTotal ? (
            <p className="text-xs text-warning">
              {m.admin.ordersPage.overrideReduceWarn}
            </p>
          ) : null)}
        {err && <p className="text-xs text-danger">{err}</p>}
        <FormActions
          busy={busy !== ""}
          onSave={() => void submitOverride()}
          onCancel={() => setConfirmingOverride(false)}
          saveLabel={m.admin.ordersPage.overrideConfirmBtn}
          cancelLabel={m.admin.ordersPage.overrideBackBtn}
        />
      </div>
    );
  }

  if (overriding) {
    return (
      <div className="w-full space-y-2" onClick={(e) => e.stopPropagation()}>
        <p className="text-xs font-medium">{m.admin.ordersPage.overrideBtn}</p>
        {/* **عملةُ ثمن البضاعة — للمشتريات وحدَها** (الأمانةُ بلا ثمن، والأجرةُ ليرةٌ دائماً). */}
        {o.custom_mode === "purchase" && (
          <Chips<"SYP" | "USD">
            items={[
              { id: "SYP", label: m.admin.ordersPage.overrideCurSyp },
              { id: "USD", label: m.admin.ordersPage.overrideCurUsd },
            ]}
            value={overrideCur}
            onChange={setOverrideCur}
          />
        )}
        <Input
          type="number"
          inputMode={overrideCur === "USD" ? "decimal" : "numeric"}
          step={overrideCur === "USD" ? "0.01" : "1"}
          placeholder={m.admin.ordersPage.overrideGoodsLabel}
          value={overrideGoods}
          onChange={(e) => setOverrideGoods(e.target.value)}
        />
        <Input
          type="number"
          inputMode="numeric"
          placeholder={m.admin.ordersPage.overrideFeeLabel}
          value={overrideFee}
          onChange={(e) => setOverrideFee(e.target.value)}
        />
        <Input
          placeholder={m.admin.ordersPage.overrideReasonLabel}
          value={reason}
          onChange={(e) => {
            setReason(e.target.value);
            setErr("");
          }}
        />
        {/* **وبعد الاستلام الزيادةُ تنتظر الزبون** — كما يفعل الخادم (`AdminOverrideCustomQuote`). */}
        {o.picked_up_at && (
          <p className="text-xs text-ink-muted">
            {m.admin.ordersPage.overridePostPickupHint}
          </p>
        )}
        {err && <p className="text-xs text-danger">{err}</p>}
        <FormActions
          busy={reason.trim() === ""}
          onSave={() => {
            if (
              Number.isFinite(Number(overrideGoods)) &&
              Number.isFinite(Number(overrideFee)) &&
              reason.trim() !== ""
            ) {
              setErr("");
              setConfirmingOverride(true);
            }
          }}
          onCancel={() => {
            setOverriding(false);
            setOverrideGoods("");
            setOverrideFee("");
            setReason("");
            setErr("");
          }}
          saveLabel={m.common.next}
        />
      </div>
    );
  }

  return (
    <>
      {/* ══════════════════════════════════════════════════════════════
        * **وتبديلُ حالِ الطلب تدخّلٌ تشغيليّ** (٢٠٢٦-٠٩-١٣)
        * ══════════════════════════════════════════════════════════════
        *
        * **وقِيس في متصفّحٍ على التجهيز**: **الماليّةُ رأت «قبول»
        * و«رفض» و«فشل التوصيل»** — **وهي لا تملك `orders.intervene`،
        * فكلُّ ضغطةٍ تُردّ ٤٠٣.** **وشرطُ المالك (بندُ ٨) ألّا تراها.**
        *
        * **وخارطةُ `opsNext` تقول أيَّ انتقالٍ يصلح** — **وهذه تقول
        * من يملك أن ينتقل.** */}
      {canIntervene && next.map((to, i) => {
        const destructive = DESTRUCTIVE.has(to);
        // **الأساسيُّ واحد**: أوّلُ انتقالٍ غيرِ هدّام، وما بعده ثانويّ.
        const main = !destructive && next.findIndex((t) => !DESTRUCTIVE.has(t)) === i;
        return (
          <Button
            key={to}
            variant={destructive ? "danger-outline" : main ? "primary" : "secondary"}
            disabled={busy !== ""}
            onClick={() => (destructive ? setAsking(to) : void go(to, ""))}
          >
            <BtnLabel icon={ACTION_ICONS[to] ?? IconCheck}>{ACTION_LABELS[to] ?? to}</BtnLabel>
          </Button>
        );
      })}
      {/* **«تصحيح: الطلب انلغى»** — بجانب «استرجاع»، للأدمن وحدَه وعلى الطلب العاديّ المسلَّم
          (قرارُ المالك ٢٠٢٦-١٠-٢٨). الخاصُّ و«لدي توصيلة» يردّهما الخادم. */}
      {canIntervene && isAdmin && o.status === "delivered" && o.kind === "standard" && (
        <Button
          variant="danger-outline"
          disabled={busy !== ""}
          onClick={() => {
            setReason("");
            setErr("");
            setUndelivering(true);
          }}
        >
          <BtnLabel icon={IconReturn}>{m.admin.ordersPage.undeliverButton}</BtnLabel>
        </Button>
      )}
      {notice && (
        <span className="rounded-control bg-success-tint px-2.5 py-1 text-xs text-success">
          {notice}
        </span>
      )}

      {/* ══════════════════════════════════════════════════════════════
          **تعديلُ عرض الطلب الخاصّ — بيدِ من يملك التدخّل**
          ══════════════════════════════════════════════════════════════

          **ولا يُعرض إلّا على خاصٍّ قائم**: الخادمُ يردّ `custom_locked` على
          طلبٍ أُغلق، **وزرٌّ يُعرض ولا يفعل أسوأُ من زرٍّ غائب.** */}
      {/* **وبعد توثيق الأجرة وحتّى التسليم** (المالك ٢٠٢٦-١١-٠٣، ناقضاً «قبل الاستلام وحدَه»
          ٢٠٢٦-١٠-٢٢) — قبلها لا سعرَ يُعدَّل، وبعد الانتهاء يقفله الخادم (`custom_locked`).
          **وبعد الاستلام**: النقصُ فوراً، والزيادةُ توقف التسليمَ حتّى يؤكّدها الزبون. */}
      {o.kind === "custom" &&
        canIntervene &&
        o.custom_fee != null &&
        !CLOSED_STATUSES.has(o.status) && (
          <Button
            variant="secondary"
            disabled={busy !== ""}
            onClick={() => {
              const usd = o.custom_goods_usd ?? null;
              setOverrideCur(usd != null ? "USD" : "SYP");
              setOverrideGoods(usd != null ? String(usd / 100) : String(o.custom_goods_amount ?? 0));
              setOverrideFee(String(o.custom_fee ?? 0));
              setReason("");
              setErr("");
              setOverriding(true);
            }}
          >
            <BtnLabel icon={IconEdit}>{m.admin.ordersPage.overrideBtn}</BtnLabel>
          </Button>
        )}

      {/* **«كان من: …»** — طلبٌ قُلب «من متجرٍ غير تابع» يقول متجرَه الأوّل (٢٠٢٦-١٠-٢٩). */}
      {o.ext_store_merchant_name && (
        <p className="w-full text-xs text-ink-muted">
          {m.admin.ordersPage.extStoreWasFrom.replace("{name}", o.ext_store_merchant_name)}
        </p>
      )}
      {/* **«طلب واتساب · أنشأه …»** — من كتبه من الموظّفين (قرارُ المالك ٢٠٢٦-١١-٠٥). */}
      {o.origin === "whatsapp" && (
        <p className="w-full text-xs text-ink-muted">
          {o.created_by_name
            ? m.admin.ordersPage.whatsAppBy.replace("{name}", o.created_by_name)
            : m.admin.ordersPage.kindWhatsApp}
        </p>
      )}
      {/* **مشترياتٌ من متجرٍ تابعٍ إلنا** (قرارُ المالك ٢٠٢٦-١٠-١٥) — يُربط قبل توثيق الثمن،
          ويُرسَل له الطلبُ على واتساب بالبابين القائمين. **والخادمُ يحرس الشروط.** */}
      {o.kind === "custom" &&
        o.custom_mode === "purchase" &&
        canIntervene &&
        !CLOSED_STATUSES.has(o.status) && (
          <PartnerStoreBox
            o={o}
            busy={busy !== ""}
            onSend={() => void forwardToMerchant()}
            onChanged={onChanged}
          />
        )}

      {/* **ما بعد الفشل — سؤالان لا يُجيبهما النظام وحده.**

          طلبٌ فشل يترك طعاماً مطبوخاً ورحلةً مقطوعة. والقيدُ المالي لا يقع
          تلقائياً لأنّ الجواب ليس في القاعدة: **أاستردّ المتجرُ بضاعته؟ وكم
          يستحقّ السائقُ عن مشوارٍ لم يُثمر؟** يجيبهما من رأى، لا من حسب. */}
      {/* ══════════════════════════════════════════════════════════════
        * **وتسويةُ البضاعة قيدٌ ماليّ** (٢٠٢٦-٠٩-١٣)
        * ══════════════════════════════════════════════════════════════
        *
        * **و`POST /orders/{id}/settle-goods` بـ`finance.manage`** —
        * **وقِيس: موظّفُ العمليّات كان يرى «إلى المكتب — المنصة
        * تتحمل» وكلُّ ضغطةٍ تُردّ ٤٠٣.**
        *
        * **والجوابُ عن «أاستردّ المتجرُ؟» يُعطيه من رأى** — **لكنّ
        * القيدَ يكتبه من يملك المال.** **ومن رأى ولا يملك يُبلّغ ولا
        * يقيّد.** */}
      {/* **والبضاعةُ الراجعةُ في صندوقها** (`GoodsBox`، قرارُ المالك ٢٠٢٦-١٠-٠٤،
          البنود ١٢–١٤): **العمليّاتُ تؤكّد مكانها بعد «سلّمت البضاعة»، والماليّةُ
          تكتب تعويضَ المتجر بسقفٍ وتأكيد.** كانت الصلاحيّةُ معكوسة. */}
      {o.status === "failed" && (canIntervene || can("finance.manage")) && (
        <GoodsBox
          orderId={o.id}
          settledTo={o.goods_settled_to}
          returnTo={o.return_to}
          handedAt={o.goods_handed_at}
          acceptsReturns={o.merchant_accepts_returns}
          goodsCost={o.board?.goods_cost ?? 0}
          compensated={o.board?.store_compensated ?? 0}
          canIntervene={canIntervene}
          canFinance={can("finance.manage")}
          onChanged={onChanged}
        />
      )}

      {/* ══════════════════════════════════════════════════════════════
        * **إذنُ استثناءِ إثبات التسليم — للعمليّات وحدَها** (٢٠٢٦-٠٩-٢٧)
        * ══════════════════════════════════════════════════════════════
        *
        * **يظهر عند «وصل إلى العنوان» بلا صورةٍ بعد** — كاميرا السائق
        * معطّلةٌ فيأذن العملياتُ (قدرةُ `orders.intervene`) بالتسليم بلا
        * صورة بسببٍ إلزاميٍّ ومُدقَّق. **والسائقُ لا يأذن لنفسه.** */}
      {o.status === "at_dropoff" && !o.proof_url && canIntervene && (requirePhoto || codeRequired) && (
        <Button
          variant="secondary"
          disabled={busy !== ""}
          onClick={() => {
            setReason("");
            setProofExcepting(true);
          }}
        >
          <BtnLabel icon={IconCamera}>{m.admin.ordersPage.proofExceptionButton}</BtnLabel>
        </Button>
      )}

      {/* **كودُ التسليم لمن يملك التدخّل** (قرارُ المالك ٢٠٢٦-١٠-٠٦؛ تدقيقُ ٢٠٢٦-١٠-٢٧) — يُرسله الخادمُ
          ولا شاشةَ كانت تعرضه. **ويُعرض بضغطةٍ لا دائماً**: يقرؤه الموظّفُ للسائق بعد التحقّق من الزبون. */}
      {codeRequired && canIntervene && (o.status === "picked_up" || o.status === "on_the_way" || o.status === "at_dropoff") &&
        (code === null ? (
          <Button variant="secondary" disabled={busy !== "" || codeBusy} onClick={() => void showCode()}>
            <BtnLabel icon={IconKey}>{BOARD.showCode}</BtnLabel>
          </Button>
        ) : (
          <span className="inline-flex min-h-11 items-center justify-center gap-2 rounded-control border border-line px-3 py-1.5 text-sm">
            <IconKey size={15} className="text-ink-muted" />
            {code ? (
              <>
                <span className="text-ink-muted">{BOARD.codeLabel}:</span>
                <b dir="ltr" className="tabular-nums tracking-widest">{code}</b>
              </>
            ) : (
              <span className="text-ink-muted">{BOARD.codeNone}</span>
            )}
          </span>
        ))}

      {can("orders.communications.read") && (
        <Button variant="secondary" onClick={() => setChatOpen(true)}>
          <BtnLabel icon={IconChat}>{H.card.chatBtn}</BtnLabel>
        </Button>
      )}
      {chatOpen && <OrderChatModal orderId={o.id} orderNumber={o.number} live onClose={() => setChatOpen(false)} />}

      {/* **التحويلُ إلى المتجر — في الوضعين لا في وضعٍ واحد.**

          في «المنصة تدير» هو الفعلُ الأساسيّ: تقبل العملياتُ نيابةً عن المتجر
          ثم تُحوّل إليه الطلب، ولا تعلن بدء تحضيرٍ لم تبدأه.

          وفي «المتجر يدير» يبقى بيدها: **المطعمُ لا يردّ على بوّابته أحياناً**
          — والطلبُ الذي في الشاشة لا يُطبخ حتى يراه أحد. فتُحوّله على واتساب
          حيث يعمل صاحبُه أصلاً، وهو ثانويٌّ هنا لا أساسيّ.

          والنافذةُ حتى `preparing`: بعد بدء الطبخ لم يعد المطبخُ يحتاج خبراً. */}
      {/* **وإخبارُ المتجر يَسِم الطلبَ** (`POST /orders/{id}/whatsapp`)
        * — **فهو تدخّلٌ لا قراءة.** */}
      {/* **وفي الطلب من أكثر من متجر** يُرسَل لكلّ متجرٍ من صندوقه (`PartsBoxes`)، فلا زرَّ للطلب كلِّه. */}
      {canIntervene && (o.status === "accepted" || o.status === "preparing") && !o.parts?.length && (
        <Button
          variant={
            o.sent_to_merchant_at || selfManage ? "secondary" : "primary"
          }
          disabled={busy !== ""}
          onClick={askThenForward}
        >
          {/* **والأيقونةُ تقول القناة قبل الكلمة.**

              «تحويلٌ إلى المتجر» لا تقول كيف — **ومن ضغطها أوّلَ مرّةٍ فوجئ
              بنافذة واتساب تُفتح.** والرمزُ يقولها في نظرة. */}
          <BtnLabel icon={IconWhatsApp}>
            {o.sent_to_merchant_at
              ? m.admin.ordersPage.sentWhatsApp
              : m.admin.ordersPage.sendWhatsApp}
          </BtnLabel>
        </Button>
      )}
      {canIntervene && !o.parts?.length && !o.sent_to_merchant_at && (o.status === "accepted" || o.status === "preparing") && (
        <Button variant="secondary" disabled={busy !== ""} onClick={() => void forwardManual()}>
          <BtnLabel icon={IconCheck}>{m.admin.ordersPage.sendManual}</BtnLabel>
        </Button>
      )}

      {/* **«أعد الإرسال على واتساب» بعد التحويل وقبل الاستلام** (المالك ٢٠٢٦-١٠-٢٥: «لازم يطلع لأنّ
          أحياناً تفشل») — الرسالةُ لم تصل أو ضاعت عند المتجر. **ولا يُعيد الإنزالَ ولا يفكّ السائق**
          (يحرسه المحرّك: الإنزالُ من «مقبول/تحضير» وحدَهما). */}
      {canIntervene &&
        !o.parts?.length &&
        !!o.sent_to_merchant_at &&
        o.kind !== "custom" &&
        o.kind !== "merchant_delivery" &&
        (o.status === "dispatching" || o.status === "assigned" || o.status === "at_pickup") && (
          <Button variant="secondary" disabled={busy !== ""} onClick={() => void forwardToMerchant()}>
            <BtnLabel icon={IconWhatsApp}>{m.admin.ordersPage.resendWhatsApp}</BtnLabel>
          </Button>
        )}

      <Modal
        open={noDriverWarn}
        onClose={() => setNoDriverWarn(false)}
        title={m.admin.ordersPage.noDriverTitle}
      >
        <p className="mb-4 text-sm text-ink-muted">
          {m.admin.ordersPage.noDriverBody}
        </p>
        <div className="flex gap-2">
          <Button variant="secondary" onClick={() => setNoDriverWarn(false)}>
            {m.admin.ordersPage.noDriverWait}
          </Button>
          {/* **والتحويلُ يبقى متاحاً** — المنعُ يقرّر عن المالك ما لا يعرفه. */}
          <Button variant="primary" onClick={() => void forwardToMerchant()}>
            {m.admin.ordersPage.noDriverAnyway}
          </Button>
        </div>
      </Modal>
      {/* **الإسنادُ اليدويّ احتياطٌ لا أصل.**

          **وزرٌّ متاحٌ دائماً يُستعمل دائماً** — فيصير هو الطريقَ ويصير ترتيبُ
          السائقين زينة. فلا يظهر إلّا حين **يعجز الطابورُ**: مضت المهلةُ ولم
          يلتقطه أحد.

          والأدمنُ يراه دائماً — تجاوزُ المالك. */}
      {/* **ولماذا لا يلتقطه أحد — يُقال هنا لا في تنبيهٍ بعد عشر دقائق.**

          طلبٌ فوق سقف النقد لا يظهر لسائقٍ أبداً، **والعملياتُ ترى «جارٍ إسناد
          سائق» وتنتظر من لن يأتي.** والصمتُ أسوأُ من الرفض: الرفضُ يُقرأ
          ويُعالَج، **والصمتُ يُنتظَر.** */}
      {o.blocked_reason && <Alert tone="warning">{o.blocked_reason}</Alert>}

      {/* **التحويلُ إلى متجرٍ آخر — قاعدةٌ احتياطية.**

          سياسةُ الإخفاء تمنع الحاجةَ إليه: صنفٌ غيرُ متاحٍ لا يُعرض. **لكنّ
          الطارئَ يبقى** — والمتجرُ قد يعتذر على الواتساب.

          **ولا يظهر بعد خروج البضاعة**: المتجرُ الأوّلُ قبض عند الاستلام،
          فتحويلٌ بعدها **طلبان لا واحد.** */}
      {/* **ويُعرض في الوضعين — والمنصةُ تديرُ أشدَّ حاجةً إليه.**

          كان محجوباً في «المنصة تدير» بحجّة أنّ **«لا رفضَ من متجرٍ فيه
          أصلاً»** — فالمتجرُ خارج النظام لا يملك زرَّ رفض.

          **والحجّةُ تقلب نفسَها**: المتجرُ خارج النظام **يرفض بالكلام لا
          بالزرّ** — يعتذر على واتساب، أو ينقطع خطُّه، أو لا يردّ أصلاً.
          **ولا أثرَ لذلك في الشاشة**، فالمنصةُ وحدَها من يعلم، **وهي وحدَها
          من يستطيع أن يُنقذ الطلب.**

          **وزرٌّ محجوبٌ في الوضع الذي يحتاجه أكثر** يترك الطلبَ عالقاً بين
          متجرٍ لا يردّ وزبونٍ ينتظر — **ولا مخرجَ إلّا إلغاءٌ منعناه.**

          (قرارُ المالك ٢٠٢٦-٠٨-٠٤: «بعد تحويل الطلب للمتجر يجب أن يظهر تبديل
          المتجر — ربّما المتجرُ يرفض أو يحصل شيء، إنترنت فصل، مشكلة حدثت».)

          **ويقف عند خروج البضاعة**: المتجرُ الأوّلُ قبض عند الاستلام،
          **فتحويلٌ بعدها طلبان لا واحد.** */}
      {/* **وزرٌّ مرئيٌّ لا خافت.**

          كان `ghost` — نصّاً بلا إطارٍ ولا لون، **يُقرأ رابطاً ثانويّاً لا
          فعلاً.** ومن يبحث عنه في طارئٍ (المتجرُ لا يردّ، الزبونُ ينتظر)
          **يمرّ عليه بعينه ولا يراه.**

          **والفعلُ الاحتياطيُّ ليس فعلاً ثانويّاً**: يُستعمل نادراً،
          **ويُحتاج إليه حين لا يكون ثمّة بديل.** (قرارُ المالك ٢٠٢٦-٠٨-٠٤:
          «خلّيه زرّاً واضحاً ليكون واضحاً بصريّاً».) */}
      {/* **ولا تبديلَ لمتجرٍ لا وجودَ له** — (قرارُ المالك ٢٠٢٦-٠٨-١٠:
          «هون بالطلب الخاصّ لا يوجد داعٍ لزرّ تبديل متجر أساساً»).

          **وزرٌّ يُعرض ولا يفعل شيئاً أسوأُ من زرٍّ غائب**: من ضغطه في
          طارئٍ فتح قائمةَ متاجرَ لا علاقةَ لها بطلبٍ اشتراه سائقٌ من سوق،
          **فيظنّ أنّ الشاشةَ انكسرت أو أنّه أخطأ الطلب.** */}
      {canIntervene && TRANSFERABLE.has(o.status) &&
        // **والطلبُ من أكثر من متجر يُحوَّل قسمًا قسمًا** (`use_part_transfer`) من صندوق المتجر.
        !o.parts?.length &&
        o.kind !== "custom" &&
        // **و«لدي توصيلة» لا تُحوَّل** (البند ١١) — **وعند المتجر ببلاغٍ الزرُّ في
        // لوحة «الطلب مع السائق»** فلا يُعرض زرّان بالاسم نفسِه (المشكلة ٤).
        o.kind !== "merchant_delivery" &&
        // **ولا بعد ما استلم السائقُ البضاعة** (PD-8، قرارُ المالك ٢٠٢٦-١١-٠٦) — ولو أُعيد الطلبُ
        // للطابور بعد طارئ. **والسببُ يُقال تحت** — والخادمُ يردّ `transfer_after_pickup`.
        !o.picked_up_at &&
        !(o.status === "at_pickup" && doorVisible(o)) && (
        <Button
          variant="secondary"
          disabled={busy !== ""}
          onClick={() => setTransferring(true)}
        >
          {/* **وسهمان متبادلان يقولان «تبديل» قبل الكلمة** — وسهمٌ واحدٌ
              يُقرأ «إرسالاً» لا «استبدالاً». */}
          <BtnLabel icon={IconSwap}>{m.admin.ordersPage.transfer}</BtnLabel>
        </Button>
      )}
      {/* **«تعديل الطلب»** (قرارُ المالك ٢٠٢٦-١١-٠٣) — العاديُّ قبل الاستلام بيد من يملك التدخّل،
          **وبعده لحتّى التسليم بقدرةٍ أضيق** (`orders.edit_after_pickup`: المالكُ والأدمن) لأنّه يكتب
          قيدَ تصحيحٍ لحقّ المتجر. **والخادمُ يقرّر المالَ كلَّه** ويردّ ما لا يجوز. */}
      {canIntervene &&
        o.kind === "standard" &&
        !CLOSED_STATUSES.has(o.status) &&
        (!o.picked_up_at || can("orders.edit_after_pickup")) && (
        <Button
          variant="secondary"
          disabled={busy !== ""}
          onClick={() => setEditing(true)}
        >
          <BtnLabel icon={IconEdit}>{m.admin.ordersPage.orderEdit.button}</BtnLabel>
        </Button>
      )}
      {/* **«تعديل الأجرة»** (قرارُ المالك ٢٠٢٦-١١-١٨) — على كلّ الأنواع (عاديّ · خاصّ · توصيلة ·
          واتساب) لحتّى التسليم، بقدرة تعديل الطلب نفسِها. **والخادمُ يحسب ويردّ** ما لا يجوز (نقدٌ
          قُبض، أو محفظةُ متجرٍ لا تكفي). والخاصُّ قبل توثيق أجرته بابُه «تعديل عرض السعر». */}
      {canIntervene &&
        !CLOSED_STATUSES.has(o.status) &&
        (o.kind !== "custom" || o.custom_fee != null) && (
        <Button
          variant="secondary"
          disabled={busy !== ""}
          onClick={() => setFeeEditing(true)}
        >
          <BtnLabel icon={IconEdit}>{m.admin.ordersPage.feeEdit.button}</BtnLabel>
        </Button>
      )}
      {feeEditing && (
        <FeeEditor
          orderId={o.id}
          orderNumber={o.number}
          currentFee={o.kind === "custom" ? o.custom_fee ?? 0 : o.delivery_fee + (o.free_waived ?? 0)}
          onClose={() => setFeeEditing(false)}
          onDone={(res) => {
            setFeeEditing(false);
            setNotice(m.admin.ordersPage.feeEdit.done.replace("{total}", fmtMoney(res.new_total)));
            onChanged();
          }}
        />
      )}
      {/* **«عدّل ثمن الطلب» لطلب الواتساب** (قرارُ المالك ٢٠٢٦-١١-١٨) — الكابتن بيكتبه من المحل، والمكتب
          بيكتبه أو بيصحّحه من هون لحد التسليم، والزبون بتوصله رسالة المبالغ. */}
      {canIntervene && o.origin === "whatsapp" && !CLOSED_STATUSES.has(o.status) && (
        <Button variant="secondary" disabled={busy !== ""} onClick={() => setGoodsEditing(true)}>
          <BtnLabel icon={IconEdit}>{m.admin.ordersPage.goodsEdit.button}</BtnLabel>
        </Button>
      )}
      {goodsEditing && (
        <GoodsEditor
          orderId={o.id}
          orderNumber={o.number}
          current={o.fetch_amount}
          currency={o.amount_currency}
          onClose={() => setGoodsEditing(false)}
          onDone={() => {
            setGoodsEditing(false);
            setNotice(m.admin.ordersPage.goodsEdit.done);
            onChanged();
          }}
        />
      )}
      {/* **«الكابتن طلب تعديل الأجرة»** (قرارُ المالك ٢٠٢٦-١١-١٨) — وافق أو ارفض بمعاينة المحرّك. */}
      {o.board?.fee_request && !CLOSED_STATUSES.has(o.status) && (
        <FeeRequestBox key={o.board.fee_request.id} orderId={o.id} request={o.board.fee_request} onChanged={onChanged} />
      )}
      {/* **طلب تعديل من الكابتن** (قرارُ المالك ٢٠٢٦-١١-١٠) — وافق أو ارفض بمعاينة المحرّك. */}
      {o.board?.edit_request_at && !CLOSED_STATUSES.has(o.status) && (
        <EditRequestBox key={o.board.edit_request_at} orderId={o.id} onChanged={onChanged} />
      )}
      {editing && (
        <OrderEditor
          orderId={o.id}
          orderNumber={o.number}
          afterPickup={!!o.picked_up_at}
          onClose={() => setEditing(false)}
          onDone={(res) => {
            setEditing(false);
            setNotice(m.admin.ordersPage.orderEdit.done.replace("{total}", fmtMoney(res.new_total)));
            onChanged();
          }}
        />
      )}
      {/* **«من متجر غير تابع لنا»** (قرارُ المالك ٢٠٢٦-١٠-٢٩) — بجانب التحويل: الطلبُ العاديُّ
          النقديُّ يصير مشتريات. **والخادمُ يردّ ما تحرّك فيه مال.** */}
      {canIntervene && TRANSFERABLE.has(o.status) &&
        o.kind !== "custom" &&
        o.kind !== "merchant_delivery" &&
        !!o.picked_up_at && (
        <p className="w-full text-xs text-ink-muted">{m.admin.ordersPage.transferAfterPickup}</p>
      )}
      {canIntervene && TRANSFERABLE.has(o.status) &&
        o.kind === "standard" &&
        !o.picked_up_at &&
        o.payment_method === "cash" &&
        (o.wallet_paid ?? 0) === 0 && (
        <Button
          variant="danger-outline"
          disabled={busy !== ""}
          onClick={() => {
            setReason("");
            setErr("");
            setExtStoring(true);
          }}
        >
          <BtnLabel icon={IconStore}>{m.admin.ordersPage.extStoreButton}</BtnLabel>
        </Button>
      )}

      {/* **«دقّق حساب هذا الطلب» شيل من الكرت** (قرارُ المالك ٢٠٢٦-١٠-٢٧: «ماله فايدة») — الحسابُ
          يُصحَّح مع كلّ انتقال، وصحّةُ الدفتر تكشف الخلل. **والبابُ باقٍ في المحرّك**
          (`POST /admin/orders/{id}/recompute`) لمن احتاجه بعد إصلاح معادلة. */}

      {canAssign && assignReady && (
        <Button
          variant="secondary"
          disabled={busy !== ""}
          onClick={() => setAssigning(true)}
        >
          <BtnLabel icon={IconMoto}>{m.admin.ordersPage.assignHere}</BtnLabel>
        </Button>
      )}
      {/* **ومتى يظهر الإسنادُ يُقال قبل أوانه** (تدقيقُ ٢٠٢٦-١٠-٢٧) — كان الزرُّ يظهر فجأةً بلا كلمة. */}
      {canAssign && !assignReady && (
        <p className="w-full text-xs text-ink-muted">
          {BOARD.assignAfter.replace(
            "{n}",
            fmtNum(Math.max(1, Math.ceil((assignAfterMin * 60_000 - (now - new Date(waitingSince).getTime())) / 60_000))),
          )}
        </p>
      )}
      {assigning && (
        <AssignDialog
          orderId={o.id}
          orderNumber={o.number}
          onClose={() => setAssigning(false)}
          onDone={() => {
            setAssigning(false);
            onChanged();
          }}
        />
      )}
      {canIntervene && onEnd && !doorVisible(o) && (o.status === "picked_up" || o.status === "on_the_way") && (
        <Button variant="danger-outline" disabled={busy !== ""} onClick={onEnd}>
          <BtnLabel icon={IconClose}>{BOARD.endOrder}</BtnLabel>
        </Button>
      )}
      {canIntervene && !!o.driver_name && (beforePickup ||
        o.status === "picked_up" || o.status === "on_the_way" || o.status === "at_dropoff") && (
          <Button
            variant="danger-outline"
            disabled={busy !== ""}
            onClick={() => {
              setReason("");
              setErr("");
              if (beforePickup) setSwapping(true);
              else setReleasing(true);
            }}
          >
            <BtnLabel icon={IconSwap}>{BOARD.release.swap}</BtnLabel>
          </Button>
        )}
      {swapping && (
        <AssignDialog
          orderId={o.id}
          orderNumber={o.number}
          swapFrom={o.driver_name ?? ""}
          onClose={() => setSwapping(false)}
          onDone={() => {
            setSwapping(false);
            onChanged();
          }}
        />
      )}
      {err && <p className="order-2 w-full text-xs text-danger">{err}</p>}
      {note && <p className="order-2 w-full text-xs text-muted">{note}</p>}
    </>
  );
}

/**
 * **الفاتورة — مكوّنٌ واحدٌ للبطاقة وللنافذة.**
 *
 * تُعرض كاملةً في البطاقة، **وفي الجدول خلف زرّ**: فاتورةٌ من عشرة سطورٍ تُفسد
 * صفَّ جدول — **ترتفع الصفوفُ وتتباين أطوالُها فيُقرأ الجدولُ عشوائياً.**
 *
 * **ونسختان تفترقان يوماً** — فتقول البطاقةُ رقماً وتقول النافذةُ غيرَه.
 */
/** **نوعُ الطلب بكلمته** — عاديّ · توصيلة · مشتريات · أمانة. */
/**
 * **«حوّله لمتجر تابع إلنا»** — قرارُ المالك ٢٠٢٦-١٠-١٥.
 *
 * **قبل توثيق الثمن**: زرٌّ يفتح قائمةَ المتاجر الفعّالة بالبحث، فيُربط المختار.
 * **وبعد الربط**: اسمُه ونسبتُه، وزرُّ الإرسال على واتساب (البابُ القائمُ نفسُه)،
 * و«إلغاء الربط». **والنسبةُ والشروطُ من الخادم** — والشاشةُ تعرض ما ردّه.
 */
function PartnerStoreBox({
  o,
  busy,
  onSend,
  onChanged,
}: {
  o: OrderRow;
  busy: boolean;
  onSend: () => void;
  onChanged: () => void;
}) {
  const OP = m.admin.ordersPage;
  const [picking, setPicking] = useState(false);
  const [pickQuery, setPickQuery] = useState("");
  const [stores, setStores] = useState<{ id: string; name: string; number: number }[]>([]);
  const [working, setWorking] = useState(false);
  const [err, setErr] = useState("");
  // **والربطُ قبل توثيق الثمن وحدَه، والفكُّ حتّى التسليم** (المالك ٢٠٢٦-١٠-٢٥: «خيار الإلغاء
  // يظل موجود بالكرت لآخر لحظة») — والعمولةُ تُحسب عند التسليم من الربط القائم.
  const goodsDone = o.custom_goods_amount != null && !o.custom_goods_pending;
  const ended = ["delivered", "cancelled", "rejected", "failed", "refunded"].includes(o.status);
  const linked = !!o.partner_merchant_id;

  async function openPicker() {
    setErr("");
    setPicking(true);
    try {
      const all: { id: string; name: string; number: number }[] = [];
      for (let p = 1; p <= 50; p++) {
        const r = await api<{ merchants: { id: string; name: string; number: number }[]; total: number }>(
          `/api/v1/admin/merchants?status=active&per_page=100&page=${p}`,
        );
        const got = r.merchants ?? [];
        all.push(...got);
        if (all.length >= r.total || got.length === 0) break;
      }
      setStores(all);
    } catch (e) {
      setErr(e instanceof ApiError ? translateKey(e.body.message_key) : m.errors.internal);
    }
  }

  async function change(merchantId: string) {
    setWorking(true);
    setErr("");
    try {
      await api(`/api/v1/admin/orders/${o.id}/partner`, {
        method: merchantId ? "POST" : "DELETE",
        body: merchantId ? JSON.stringify({ merchant_id: merchantId }) : undefined,
      });
      setPicking(false);
      onChanged();
    } catch (e) {
      setErr(e instanceof ApiError ? translateKey(e.body.message_key) : m.errors.internal);
    } finally {
      setWorking(false);
    }
  }

  if (!linked && goodsDone) return null;
  // **سطرٌ كاملٌ فوق الأزرار** (المالك ٢٠٢٦-١٠-٢٢: «الأزرار يخرب شكلها، لازم يظل الشكل نفسه»)
  // — كان صندوقاً بعرض زرٍّ بين الأزرار، فيلتفّ ما فيه ويصغر.
  return (
    <div className="order-first flex basis-full flex-col gap-1.5">
      {!linked ? (
        <Button
          variant="secondary"
          className="inline-flex min-h-11 w-full items-center justify-center gap-2"
          disabled={busy || working}
          onClick={() => void openPicker()}
        >
          <BtnLabel icon={IconStore}>{OP.partnerLinkBtn}</BtnLabel>
        </Button>
      ) : (
        <>
          <p className="text-xs font-bold text-ink">
            {OP.partnerLinked
              .replace("{name}", o.partner_merchant_name ?? "")
              .replace("{pct}", fmtNum(o.partner_commission_percent_exact ?? o.partner_commission_percent ?? 0))}
          </p>
          {/* **عمولةُ المنصّة بمبلغها** (المالك ٢٠٢٦-١٠-٢٥) — بقاعدة المحرّك نفسِها (`customStoreCut`:
              ثمنُ البضاعة × النسبة بمنزلتين، بترٌ لا تقريب)، وقبل توثيق الثمن تُقال النسبةُ وحدَها. */}
          {(() => {
            const pct = o.partner_commission_percent_exact ?? o.partner_commission_percent ?? 0;
            if (pct <= 0) return <p className="text-xs text-ink-muted">{OP.partnerNoCommission}</p>;
            if (!goodsDone) return <p className="text-xs text-ink-muted">{OP.partnerCommissionLater}</p>;
            // **بضاعةُ الدولار تُحسب العمولةُ عليها بمعادلها بالليرة** (المحرّك يرسله).
            const goods = o.custom_goods_usd != null ? o.goods_usd_syp ?? 0 : o.custom_goods_amount ?? 0;
            const cut = Math.min(goods, Math.floor((goods * Math.round(pct * 100) + 5000) / 10000)); // لأقرب ليرة كالخادم
            return (
              <p className="text-xs font-bold text-success">
                {OP.partnerCommissionAmount}: <Money value={cut} />
                <span className="font-normal text-ink-muted">
                  {" "}
                  {OP.partnerCommissionOf.replace("{goods}", fmtNum(goods))}
                </span>
              </p>
            );
          })()}
          {o.custom_store_paid != null && (
            <p className="text-xs text-ink-muted">
              {OP.partnerStorePaid}: <Money value={o.custom_store_paid} />
            </p>
          )}
          <div className="grid grid-cols-2 gap-2 [&>button]:inline-flex [&>button]:min-h-11 [&>button]:w-full [&>button]:min-w-0 [&>button]:items-center [&>button]:justify-center [&>button]:!px-2">
            {/* **بشكل أزرار البطاقة** (المالك ٢٠٢٦-١١-٠٣) — المملوءُ للخطوة الأساسيّة وحدَها،
                والأحمرُ بإطارٍ للفكّ. */}
            <Button variant="secondary" disabled={busy || working} onClick={onSend}>
              <BtnLabel icon={IconWhatsApp}>{o.sent_to_merchant_at ? OP.partnerSent : OP.partnerSend}</BtnLabel>
            </Button>
            {!ended && (
              <Button variant="danger-outline" disabled={busy || working} onClick={() => void change("")}>
                <BtnLabel icon={IconClose}>{OP.partnerUnlink}</BtnLabel>
              </Button>
            )}
          </div>
        </>
      )}
      {err && <p className="text-xs text-danger">{err}</p>}
      <Modal open={picking} onClose={() => setPicking(false)} title={OP.partnerPickTitle}>
        {/* **بحثٌ وتحتَه القائمةُ ظاهرة** (المالك ٢٠٢٦-١٠-٢٢) — كانت قائمةً منسدلةً تنقصّ
            داخل النافذة فلا يُرى منها إلا حقلُ البحث. */}
        <div className="mb-3 flex flex-col gap-2">
          <Input
            aria-label={OP.partnerSearch}
            placeholder={OP.partnerSearch}
            value={pickQuery}
            onChange={(e) => setPickQuery(e.target.value)}
          />
          <ul className="max-h-72 overflow-y-auto rounded-control border border-line">
            {stores
              .filter((x) => !pickQuery.trim() || storeLabel(x.name, x.number).includes(pickQuery.trim()))
              .map((x) => (
                <li key={x.id}>
                  <button
                    type="button"
                    disabled={working}
                    onClick={() => void change(x.id)}
                    className="flex w-full items-center gap-2 border-b border-line-soft px-3 py-2 text-start text-sm last:border-b-0 hover:bg-accent-tint"
                  >
                    <IconStore size={14} className="shrink-0 text-ink-dim" />
                    {storeLabel(x.name, x.number)}
                  </button>
                </li>
              ))}
          </ul>
        </div>
        {stores.length === 0 && !err && (
          <p className="mb-3 text-xs text-ink-muted">{OP.partnerNoResults}</p>
        )}
        {err && <p className="mb-3 text-xs text-danger">{err}</p>}
      </Modal>
    </div>
  );
}

/**
 * **نوعُ الطلب بلونه وأيقونته** (ملاحظةُ المالك ٢٠٢٦-١٠-٢٢: «لازم يكون بشكل مرتب واضح أكثر»)
 * — عاديٌّ أزرق · مشترياتٌ برتقاليّ · أمانةٌ بنفسجيّ · «لدي توصيلة» سماويّ. **والأخضرُ للمكتمل
 * والأحمرُ للمشاكل** فلا يلتبس.
 */
function KindBadge({ o }: { o: OrderRow }) {
  // **تعبئةٌ صلبةٌ والنصُّ والأيقونةُ أبيضان** (المالك ٢٠٢٦-١٠-٢٢: «لون ابيض والايقونة وخلفية
  // البطاقة ملونة»).
  // **«طلب واتساب» بلونه** (قرارُ المالك ٢٠٢٦-١١-٠٥) — كتبه المكتبُ من رسالة واتساب.
  const look =
    o.origin === "whatsapp"
      ? { bg: "bg-teal-solid", Icon: IconWhatsApp }
      : o.kind === "merchant_delivery"
      ? o.delivery_mode === "fetch"
        ? { bg: "bg-primary-solid", Icon: IconSwap }
        : { bg: "bg-sky-solid", Icon: IconStore }
      : o.kind === "custom"
        ? o.custom_mode === "amanah"
          ? { bg: "bg-violet-solid", Icon: IconCatOther }
          : { bg: "bg-warning-solid", Icon: IconBag }
        : { bg: "bg-info-solid", Icon: IconCart };
  return (
    <span className={`inline-flex items-center gap-1 rounded-badge px-2.5 py-1 text-sm font-bold text-on-solid ${look.bg}`}>
      <look.Icon size={14} />
      {kindLabel(o)}
    </span>
  );
}

function kindLabel(o: OrderRow): string {
  const OP = m.admin.ordersPage;
  if (o.origin === "whatsapp") return OP.kindWhatsApp;
  if (o.kind === "merchant_delivery") return o.delivery_mode === "fetch" ? OP.kindMdFetch : OP.kindMdSend;
  // **«أمانة مُرسلة»** (قرارُ المالك ٢٠٢٦-١١-١٩) — من عنوان الزبون للمستلِم، والأجرةُ عند الاستلام.
  if (o.kind === "custom" && o.custom_mode === "amanah" && o.amanah_direction === "send") return OP.kindAmanahSend;
  if (o.kind === "custom") return o.custom_mode === "amanah" ? OP.kindAmanah : OP.kindPurchase;
  return OP.kindStd;
}

/**
 * **الحالاتُ التي يُحذف فيها صنفٌ غيرُ متوفّر** — كلُّها قبل الاستلام، **والخادمُ
 * يحرسها** (`item_unavailable_too_late`). وزرٌّ لا يُعرض حيث لا يفعل.
 */
const ITEM_UNAVAILABLE_FROM = new Set([
  "pending",
  "accepted",
  "preparing",
  "dispatching",
  "assigned",
  "at_pickup",
]);

function InvoiceList({
  o,
  onChanged,
  canEdit = false,
  editable = false,
}: {
  o: OrderRow;
  onChanged?: () => void;
  /** **من يملك التدخّل** (`orders.intervene`) — يرى «غير متوفر» على كلّ سطر. */
  canEdit?: boolean;
  /**
   * **تُعدَّل الفاتورةُ من البطاقة** (قرارُ المالك ٢٠٢٦-١١-٠٣) — «−/+/حذف» على كلّ سطرٍ و«+ صنف»
   * تفتح «تعديل الطلب» مملوءاً: **السببُ والمعاينةُ من الخادم والتأكيدُ كما هي.**
   */
  editable?: boolean;
}) {
  const OP = m.admin.ordersPage;
  const [editQty, setEditQty] = useState<Record<string, number> | null>(null);
  // ══════════════════════════════════════════════════════════════════
  // **صنفٌ غيرُ متوفّر — يحذفه المكتبُ بتأكيد** (قرارُ المالك ٢٠٢٦-١٠-١٥)
  // ══════════════════════════════════════════════════════════════════
  //
  // **والحسبةُ كلُّها في الخادم** — المجموعُ والنقدُ وردُّ المحفظة والكود؛
  // **فالشاشةُ تسأل وتُظهر ما ردّه.** والسطرُ الأخيرُ يردّه الخادمُ برسالته.
  const [unavail, setUnavail] = useState<{ id: string; name: string; qty: number } | null>(null);
  const [unavailQty, setUnavailQty] = useState("");
  const [unavailBusy, setUnavailBusy] = useState(false);
  const [unavailErr, setUnavailErr] = useState("");
  const canUnavail =
    canEdit &&
    (o.kind ?? "standard") === "standard" &&
    ITEM_UNAVAILABLE_FROM.has(o.status) &&
    // **ولا بعد الاستلام ولو عاد الطلبُ للطابور** (PD-8) — تصحيحُه من «تعديل الطلب».
    !o.picked_up_at &&
    (o.items ?? []).length > 0;
  async function submitUnavailable() {
    if (!unavail) return;
    const n = unavailQty.trim() === "" ? 0 : Math.round(Number(unavailQty));
    if (!Number.isFinite(n) || n < 0) {
      setUnavailErr(m.errors.validation);
      return;
    }
    setUnavailBusy(true);
    setUnavailErr("");
    try {
      await api(`/api/v1/admin/orders/${o.id}/items/${unavail.id}/unavailable`, {
        method: "POST",
        body: JSON.stringify(n > 0 && n < unavail.qty ? { qty: n } : {}),
      });
      setUnavail(null);
      setUnavailQty("");
      onChanged?.();
    } catch (e) {
      setUnavailErr(
        e instanceof ApiError ? translateKey(e.body.message_key) : m.errors.internal,
      );
    } finally {
      setUnavailBusy(false);
    }
  }
  // **والطلبُ الخاصُّ لا بنودَ له** — سطرٌ كتبه الزبون، ومبلغٌ اتّفق عليه
  // الطرفان. **وفاتورةٌ فارغةٌ تُقرأ عطباً** لا «لا شيءَ هنا».
  //
  // (قرارُ المالك ٢٠٢٦-٠٨-٠٩: «يجب أن يظهر السعر وسعر التوصيل — هي بيانات
  //  تهمّ الإدارة حتّى ولو ما تأخذ شيئاً».)
  //
  // **وهي حجّةٌ عند الخلاف**: من ادّعى أنّه دفع أكثر، أو أنّ الأجرة كانت
  // أقلّ، **يُرجَع إلى ما وُثّق.** ولولاه لبقيت كلمةٌ ضدّ كلمة.
  // ══════════════════════════════════════════════════════════════════
  // **«لدي توصيلة» — بتفاصيلها كاملةً** (ملاحظةُ المالك ٢٠٢٦-١٠-١٢: «لازم يكون
  // واضح مين يدفع الأجرة، واسم المستلم ورقمه وعنوانه، وماذا يحمل السائق»).
  // ══════════════════════════════════════════════════════════════════
  if (o.kind === "merchant_delivery") {
    const payer =
      o.fee_payer === "recipient"
        ? OP.mdPayerRecipient
        : o.fee_payer === "merchant_cash"
          ? OP.mdPayerMerchantCash
          : OP.mdPayerMerchant;
    const fetch = o.delivery_mode === "fetch";
    // **ثمنُ طلب الواتساب كتبه السائق** (قرارُ المالك ٢٠٢٦-١١-٠٦) — والزبونُ أُخبر بالمجموع.
    const waGoods = o.origin === "whatsapp" && o.fetch_amount != null;
    return (
      <ul className="space-y-1.5 text-sm">
        {/* **ونوعُ المشوار أوّلاً** (قرارُ المالك ٢٠٢٦-١٠-١٥) — الإحضارُ يقلب الوقفتين. */}
        <li className="flex items-center justify-between gap-2">
          <span className="text-ink-muted">{OP.mdMode}</span>
          <span className="font-bold">
            {fetch ? OP.mdModeFetch : OP.mdModeSend}
          </span>
        </li>
        <li className="flex items-start justify-between gap-2">
          <span className="shrink-0 text-ink-muted">{OP.mdRecipient}</span>
          <span className="text-end font-medium">
            {o.customer_name || "—"}
            {o.customer_phone ? <span className="ms-2 text-ink-muted" dir="ltr">{o.customer_phone}</span> : null}
          </span>
        </li>
        <li className="flex items-start justify-between gap-2">
          <span className="shrink-0 text-ink-muted">
            {fetch ? OP.mdPickupPlace : OP.mdAddress}
          </span>
          <span className="text-end">{o.address_text || "—"}</span>
        </li>
        <li className="flex items-start justify-between gap-2">
          <span className="shrink-0 text-ink-muted">{OP.mdParcel}</span>
          <span className="text-end font-medium">{o.parcel_note || "—"}</span>
        </li>
        <li className="flex items-center justify-between gap-2 border-t border-line-soft pt-1.5">
          <span className="text-ink-muted">{OP.mdPayer}</span>
          <span className="font-bold">{payer}</span>
        </li>
        <li className="flex items-center justify-between gap-2">
          <span className="text-ink-muted">{OP.mdFee}</span>
          <Money value={o.delivery_fee + (o.free_waived ?? 0)} small />
        </li>
        {/* **وما يقبضه من المستلِم للمتجر** — خارجَ الحساب، يُعرض وحدَه. **وفي «إحضار» تقديرُ
            المتجر** (٢٠٢٦-١٠-١٦) والمبلغُ الحقيقيُّ تحته بحال موافقته. */}
        {o.collect_amount ? (
          <li className="flex items-start justify-between gap-2 border-t border-line-soft pt-1.5">
            {/* **والشرحُ يلتفّ والمبلغُ ثابتٌ يساراً** (المالك ٢٠٢٦-١٠-٢٢: «رقم 250 متخبي ورا
                المربع») — كان النصُّ لا ينكمش فيدفع الرقمَ خارج الصندوق. */}
            {/* **وطلبُ الواتساب: الثمنُ كتبه السائقُ ووصل الزبونَ برسالة** (قرارُ المالك ٢٠٢٦-١١-٠٦). */}
            <span className="min-w-0 flex-1 text-ink-muted">
              {fetch ? OP.mdFetchEstimate : waGoods ? OP.mdWaGoods : OP.mdCollect}
              <span className="block text-xs">
                {fetch ? OP.mdFetchEstimateHint : waGoods ? OP.mdWaGoodsHint : OP.mdCollectHint}
              </span>
              {waGoods && o.amount_currency !== "USD" && (
                <span className="block text-xs font-bold text-ink">
                  {OP.mdWaTotal.replace("{total}", fmtMoney(o.collect_amount + o.cash_due))}
                </span>
              )}
            </span>
            <span className="shrink-0 whitespace-nowrap">
              {o.amount_currency === "USD" ? (
                <span className="text-sm font-bold" dir="ltr">{amountText(o.collect_amount, "USD")}</span>
              ) : (
                <Money value={o.collect_amount} small />
              )}
            </span>
          </li>
        ) : null}
        {fetch && o.fetch_amount != null ? (
          <li className="flex items-start justify-between gap-2">
            <span className="min-w-0 flex-1 text-ink-muted">
              {OP.mdFetchAmount}
              <span
                className={`block text-xs font-bold ${
                  o.fetch_amount_status === "approved"
                    ? "text-success"
                    : o.fetch_amount_status === "rejected"
                      ? "text-danger"
                      : "text-accent"
                }`}
              >
                {o.fetch_amount_status === "approved"
                  ? OP.mdFetchApproved
                  : o.fetch_amount_status === "rejected"
                    ? OP.mdFetchRejected
                    : OP.mdFetchPending}
              </span>
            </span>
            <span className="shrink-0 whitespace-nowrap">
              {o.amount_currency === "USD" ? (
                <span className="text-sm font-bold" dir="ltr">{amountText(o.fetch_amount, "USD")}</span>
              ) : (
                <Money value={o.fetch_amount} small />
              )}
            </span>
          </li>
        ) : null}
      </ul>
    );
  }
  // ══════════════════════════════════════════════════════════════════
  // **الطلبُ الخاصّ — المطلوبُ ثمّ المالُ بأسطرٍ واضحة** (ملاحظةُ المالك ٢٠٢٦-١٠-١٣ على #1003)
  // ══════════════════════════════════════════════════════════════════
  //
  // كانت البطاقةُ تقول «لم يوثق السائق المبلغ» لأمانةٍ أجرتُها ثابتةٌ من المنصّة، **وتعرض
  // نسخةَ العرض وقفلَ السعر** — أسطرٌ تقنيّةٌ لا يحتاجها الموظّف. **والأمانةُ لا ثمنَ بضاعةٍ
  // فيها**، والمشترياتُ يُنتظر ثمنُها بعد الشراء وحدَه.
  if (o.kind === "custom") {
    const amanah = o.custom_mode === "amanah";
    // **وإذنُ الكابتن بتعديل الأجرة أُلغي** (قرارُ المالك ٢٠٢٦-١٢-١١) — أجرةُ المنصّة مفروضة.
    const fixed = o.custom_fee_source === "admin_defined";
    const fee = o.custom_fee ?? (fixed ? o.custom_fee_snapshot ?? null : null);
    const goods = o.custom_goods_pending ? null : o.custom_goods_amount ?? null;
    // **بضاعةُ الدولار تُعرض كما كُتبت ولا تدخل مجموعَ الليرة** (قرارُ المالك ٢٠٢٦-١١-٠٩).
    const goodsUsd = o.custom_goods_pending ? null : o.custom_goods_usd ?? null;
    const hasGoods = goodsUsd != null || (goods != null && goods > 0);
    const confirmed = o.quote_confirmed_at != null && o.quote_confirmed_version === o.quote_version;
    const row = "flex items-center justify-between gap-2";
    return (
      <div className="space-y-2">
        <div className="rounded-control bg-field px-3 py-2">
          <p className="text-2xs text-ink-muted">{OP.customWhat}</p>
          <p className="whitespace-pre-wrap text-sm font-medium">{o.custom_request || "—"}</p>
          <CustomPhotoGrid urls={o.custom_photos} label={false} />
        </div>
        <ul className="space-y-1.5 text-sm">
          {!amanah && (
            <li className={row}>
              <span className="text-ink-muted">{OP.customGoods}</span>
              {goodsUsd != null ? (
                <span className="flex flex-col items-end">
                  <span dir="ltr" className="font-bold tabular-nums">
                    {fmtUsd(goodsUsd)}
                  </span>
                  {o.goods_fx_rate != null && (o.goods_usd_syp ?? 0) > 0 && (
                    <span className="text-xs text-ink-muted">
                      {OP.goodsFxNote
                        .replace("{rate}", fmtNum(o.goods_fx_rate))
                        .replace("{syp}", fmtNum(o.goods_usd_syp ?? 0))}
                    </span>
                  )}
                </span>
              ) : goods != null && goods > 0 ? (
                <Money value={goods} small />
              ) : (
                <span className="text-xs text-ink-muted">{OP.goodsAwait}</span>
              )}
            </li>
          )}
          <li className={row}>
            <span className="text-ink-muted">
              {OP.customFee}{" "}
              <span className="text-2xs">({fixed ? OP.feeFixedTag : OP.feeDriverTag})</span>
            </span>
            {fee != null ? (
              <Money value={fee} small />
            ) : (
              <span className="text-xs text-ink-muted">{OP.feeAwaitDriver}</span>
            )}
          </li>
          {/* **والتوصيلُ المجانيُّ يُقال** (قرارُ المالك ٢٠٢٦-١٠-٢٦) — كان المجموعُ يُعرض بالأجرة كاملةً
              والزبونُ لا يدفعها، فيُحصّل الموظّفُ أو السائقُ ما ليس له. */}
          {(o.free_waived ?? 0) > 0 && (
            <li className={`${row} font-bold text-success`}>
              <span>{OP.freeDelivery}</span>
              <span className="flex items-center gap-1">
                −<Money value={o.free_waived ?? 0} small />
              </span>
            </li>
          )}
          {fee != null && (amanah || hasGoods) && (
            <li className={`${row} border-t border-line-soft pt-1.5 font-bold`}>
              <span>{amanah ? OP.collectTotal : goodsUsd != null ? OP.customTotalSyp : OP.customTotal}</span>
              <Money value={(amanah || goodsUsd != null ? 0 : goods ?? 0) + fee - (o.free_waived ?? 0)} />
            </li>
          )}
          <li className={`${row} text-xs`}>
            <span className="text-ink-muted">{OP.customerConfirm}</span>
            <span className={confirmed ? "text-success" : "text-warning"}>
              {fee == null ? "—" : confirmed ? OP.confirmedYes : OP.confirmedWaiting}
            </span>
          </li>
          {/* **وبعد الاستلام: سعرٌ رفعه المكتبُ ينتظر الزبون، أو رفضه** (قرارُ المالك
              ٢٠٢٦-١٠-١٥) — **والتسليمُ موقوفٌ حتّى يؤكّد، والرفضُ يقرّر فيه المكتب.** */}
          {!confirmed && o.quote_confirmed_version != null && o.quote_rejected_at == null && (
            <li className="text-xs font-bold text-warning">{OP.reconfirmWaiting}</li>
          )}
          {/* **والقديمُ جنبَ الجديد** — طلبُ الكابتن أو تعديلُ المكتب (قرارُ المالك ٢٠٢٦-١١-٠٦). */}
          {!confirmed && o.quote_confirmed_version != null && o.quote_confirmed_total != null && (
            <li className={`${row} text-xs text-ink-muted`}>
              <span>{OP.reconfirmWas}</span>
              <Money value={o.quote_confirmed_total} small />
            </li>
          )}
          {o.quote_rejected_at != null && (
            <li className="text-xs font-bold text-danger">{OP.quoteRejected}</li>
          )}
          {o.quote_confirmed_at != null && (
            <li className={`${row} text-xs text-ink-muted`}>
              <span>{OP.payment}</span>
              <span>{o.payment_method === "wallet" ? OP.paymentWallet : OP.paymentCash}</span>
            </li>
          )}
          {(o.custom_reserved_amount ?? 0) > 0 && (
            <li className={`${row} text-xs`}>
              <span className="text-ink-muted">{OP.walletReservedLabel}</span>
              <Money value={o.custom_reserved_amount ?? 0} small />
            </li>
          )}
          {!amanah && <li className="pt-1 text-2xs text-ink-muted">{OP.customNote}</li>}
        </ul>
      </div>
    );
  }

  return (
    <ul className="space-y-1.5">
      {/* **سطرٌ لكلّ عنصر** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — «شاورما دبل × 3 ...... 90 ل.س»: قيمُ الخيارات
          مع الاسم (والوزنُ والنمرةُ بعد العدد)، **ومجموعُ السطر = سعرُ الوحدة × العدد**، والمشروبُ سطرٌ
          تحت الأصناف كلِّها (والمكرّرُ سطرٌ واحد). لا سطرَ إضافاتٍ ولا «للواحد». */}
      {invoiceOrder(o.items ?? []).map((it) => (
        <li key={it.id}>
          <span className="flex items-start gap-2">
            <span className="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-badge bg-primary" />
            <span className="min-w-0 flex-1">
              <span className={`font-medium ${it.returned ? "text-ink-muted line-through" : ""}`}>
                {invoiceLineText(it.name, it.qty, it.options)}
              </span>
              {it.returned && (
                <span className="ms-2 text-xs font-bold text-warning">{m.common.returnedByCustomer}</span>
              )}
              {it.note && (
                <span className="block text-xs text-accent-dark">
                  <IconEdit size={11} className="inline align-[-1px]" />{" "}
                  {it.note}
                </span>
              )}
            </span>
            <Money value={it.unit_price * it.qty} small className="shrink-0" />
          </span>
          {/* **أفعالُ السطر تحته** (قرارُ المالك ٢٠٢٦-١١-٠٣) — «−/+» والحذفُ تفتح «تعديل الطلب» بالكمّيّة
              الجديدة، و«غير متوفر» قبل الاستلام بابُه كما كان. **وسطرُ مشروبٍ مدموجٍ من أكثر من بند
              لا يُعدَّل من هنا** — البندُ الواحدُ لا يُعرف منه. */}
          {!it.returned && (it.merged_ids?.length ?? 0) <= 1 && (editable || canUnavail) && (
            <span className="ms-3.5 mt-1 flex flex-wrap items-center gap-1.5">
              {editable && (
                <>
                  <Button
                    variant="secondary"
                    size="sm"
                    className="!px-2"
                    aria-label={OP.card.lineLess}
                    title={OP.card.lineLess}
                    disabled={it.qty <= 1}
                    onClick={() => setEditQty({ [it.id]: it.qty - 1 })}
                  >
                    <IconMinus size={14} />
                  </Button>
                  <Button
                    variant="secondary"
                    size="sm"
                    className="!px-2"
                    aria-label={OP.card.lineMore}
                    title={OP.card.lineMore}
                    disabled={it.qty >= 50}
                    onClick={() => setEditQty({ [it.id]: it.qty + 1 })}
                  >
                    <IconAdd size={14} />
                  </Button>
                </>
              )}
              {canUnavail && (
                <Button
                  variant="secondary"
                  size="sm"
                  className="!px-2 text-danger"
                  onClick={() => {
                    setUnavail({ id: it.id, name: it.name, qty: it.qty });
                    setUnavailQty("");
                    setUnavailErr("");
                  }}
                >
                  {OP.itemUnavailable}
                </Button>
              )}
              {editable && (
                <Button
                  variant="danger-outline"
                  size="sm"
                  className="!px-2"
                  aria-label={OP.card.lineRemove}
                  title={OP.card.lineRemove}
                  onClick={() => setEditQty({ [it.id]: 0 })}
                >
                  <IconDelete size={14} />
                </Button>
              )}
            </span>
          )}
        </li>
      ))}
      {(o.items ?? []).length === 0 && <li className="text-ink-muted">—</li>}
      {editable && (
        <li>
          <Button variant="secondary" size="sm" onClick={() => setEditQty({})}>
            <span className="inline-flex items-center gap-1">
              <IconAdd size={14} />
              {OP.card.addItem}
            </span>
          </Button>
        </li>
      )}
      {editQty != null && (
        <OrderEditor
          orderId={o.id}
          orderNumber={o.number}
          afterPickup={!!o.picked_up_at}
          initialQty={editQty}
          onClose={() => setEditQty(null)}
          onDone={() => {
            setEditQty(null);
            onChanged?.();
          }}
        />
      )}
      <Modal
        open={unavail != null}
        onClose={() => setUnavail(null)}
        title={OP.itemUnavailableTitle}
      >
        <p className="mb-3 text-sm text-ink-muted">
          {OP.itemUnavailableBody.replace("{name}", unavail?.name ?? "")}
        </p>
        {unavail != null && unavail.qty > 1 && (
          <div className="mb-3">
            <p className="mb-1 text-xs text-ink-muted">
              {OP.itemUnavailableQty.replace("{n}", fmtNum(unavail.qty))}
            </p>
            <Input
              type="number"
              min={1}
              max={unavail.qty}
              value={unavailQty}
              onChange={(e) => setUnavailQty(e.target.value)}
            />
          </div>
        )}
        {unavailErr && <p className="mb-3 text-xs text-danger">{unavailErr}</p>}
        <div className="flex gap-2">
          <Button variant="secondary" onClick={() => setUnavail(null)}>
            {OP.itemUnavailableCancel}
          </Button>
          <Button
            variant="danger"
            disabled={unavailBusy}
            onClick={() => void submitUnavailable()}
          >
            {OP.itemUnavailableConfirm}
          </Button>
        </div>
      </Modal>

      {/* **وذيلُ الفاتورة: التوصيلُ ثمّ الإجمالي.**

              **والخصمُ يُقال حين يقع** — وسكوتُه يجعل الإجماليَّ لا يساوي ما
              فوقه، **فيُظنّ خطأً في الحساب.** */}
      {/* **والحسبةُ تُقرأ صاعدة**: أصنافٌ ← توصيلٌ ← إجمالي.

              قرارُ المالك (٢٠٢٦-٠٨-٠٤): «التوصيلَ اتركه تحت الفاتورة ليكون
              الإجماليُّ صحيحاً بصرياً — الشخصُ يعرف قيمةَ الطلب ويعرف قيمةَ
              التوصيل وكم أصبح الإجمالي».

              **ورقمٌ لا يُرى ما جُمع فيه يُصدَّق أو يُشكّ فيه بلا سبيل.** */}
      <li className="mt-2 flex items-center justify-between border-t border-line-soft pt-2 text-sm">
        <span className="text-ink-muted">{m.admin.ordersPage.goodsValue}</span>
        <Money value={o.subtotal} small />
      </li>
      <li className="flex items-center justify-between text-sm">
        <span className="text-ink-muted">{m.admin.ordersPage.deliveryFee}</span>
        {/* **والتوصيلُ بأجرته الكاملة حين يكون مجّانيّاً** (تدقيقُ الطلبات ٢٠٢٦-١٠-٢٧) — الخادمُ يرسلها صافيةً
            بعد الإعفاء، فكانت «التوصيل ٠» ثمّ «توصيل مجاني −١٠٠» والإجماليُّ لا يطابق ما فوقه. */}
        <Money value={o.delivery_fee + (o.free_waived ?? 0)} small />
      </li>
      {(o.free_waived ?? 0) > 0 && (
        <li className="flex items-center justify-between text-sm font-bold text-success">
          <span>{OP.freeDelivery}</span>
          <span className="flex items-center gap-1">
            −<Money value={o.free_waived ?? 0} small />
          </span>
        </li>
      )}
      {o.discount > 0 && (
        <li className="flex items-center justify-between text-sm text-success">
          <span>{m.admin.ordersPage.discount}</span>
          <span className="flex items-center gap-1">
            −<Money value={o.discount} small />
          </span>
        </li>
      )}
      <li className="flex items-center justify-between border-t border-line-soft pt-2">
        <span className="font-medium">{m.admin.ordersPage.total}</span>
        {/* **والعملةُ خلف كلّ رقم** — (قرارُ المالك ٢٠٢٦-٠٨-١٢:
            «العملة مو موجودة، ل.س خلف أيّ رقم — هذا غلط»).

            **ورقمٌ بلا عملةٍ يُقرأ في لوحةٍ فيها ليراتٌ ونسبٌ وأعداد**:
            «١٠٠» أهي مئةُ ليرةٍ أم مئةُ طلب؟ **والفاتورةُ أولى ما
            يُقرأ منها المال.** */}
        <Money value={o.total} className="figure text-primary-dark" />
      </li>
      {/* ══════════════════════════════════════════════════════════════
          **وطريقةُ الدفع سطرٌ تحت الإجمالي — لا لصقٌ بجانبه**
          ══════════════════════════════════════════════════════════════

          (قرارُ المالك ٢٠٢٦-٠٨-١٢: «تحت الإجمالي حطّ طريقة الدفع، وتصير
           المحفظة أو الدفع عند الاستلام».)

          **وكانت ملتصقةً بالرقم**: «نقداً عند الاستلام ٥٠٠ ل.س» تُقرأ
          جملةً واحدةً — **فيلتبس أيُّ الكلمتين وصفٌ للرقم وأيُّهما طريقة.**
          **والعينُ تمسح عموداً من الإجماليّات في بطاقاتٍ متجاورة**، ونصٌّ
          قبل الرقم يكسر استقامتَه.

          **وهي خبرٌ عن الطلب لا عن المبلغ**: أمقبوضٌ هو أم يُقبض عند
          الباب — **وسؤالٌ يُسأل وحدَه يُجاب في سطرٍ وحدَه.** */}
      <li className="flex items-center justify-between text-xs text-ink-muted">
        <span>{m.admin.ordersPage.payment}</span>
        {/* **مين دفع بالضبط** (قرارُ المالك ٢٠٢٦-١٠-٣٠) — لا «الدفع عند الاستلام» لكلّ طلب. */}
        <span>{payerLabel(o)}</span>
      </li>
    </ul>
  );
}

/**
 * **بابُ الفاتورة — أيقونةٌ في ترويسة البطاقة.**
 *
 * **والقائمةُ في البطاقة تقول ما في الطلب** (`InvoiceList`) — فهذا
 * البابُ لمن يريد **ورقةً تُطبع**: خصمٌ وضريبةٌ وترويسةٌ وتوقيع.
 *
 * **وطابعةٌ لا ورقة** — (قرارُ المالك ٢٠٢٦-٠٨-١٢). **والورقةُ تُقرأ
 * «مستند»** وفي البطاقة مستنداتٌ كثيرة: ملاحظةٌ وإثباتٌ وفاتورة.
 * **والطابعةُ تقول الفعلَ لا الشيء** — ومن رآها عرف ماذا يقع بالضغط.
 *
 * **واسمُها في `title` لا بجانبها** — صفُّ الترويسة مزدحمٌ بالعلامة
 * والشارة والرقم، **وكلمةٌ رابعةٌ تُلوي السطر.** ومن لم يعرف الأيقونةَ
 * وقف عليها فقرأ.
 */
function InvoiceButton({ order, compact = false }: { order: OrderRow; compact?: boolean }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      {/* **زرٌّ بعرض البطاقة بكلمته وأيقونته** (تدقيقُ السجلّ ٢٠٢٦-١٠-٢٧) — كان طابعةً صغيرةً بلا كتابة. */}
      <Button
        variant="secondary"
        className={compact ? "!px-3 !py-1.5 text-xs" : "w-full"}
        onClick={(e) => {
          e.stopPropagation();
          setOpen(true);
        }}
      >
        <span className="flex items-center justify-center gap-1.5">
          <IconPrint size={compact ? 14 : 15} />
          {m.admin.ordersPage.history.invoiceBtn}
        </span>
      </Button>
      {open && (
        <span onClick={(e) => e.stopPropagation()}>
          <Modal
            open
            onClose={() => setOpen(false)}
            /* **والفاتورةُ جدولُ أربعةِ أعمدة** — بعرض `md` (٤٤٨ بكسلاً)
               تُحشر أسماءُ الأصناف والمبالغُ في خانةٍ ضيّقة. */
            size="lg"
            title={`${m.admin.ordersPage.invoice} · #${order.number}`}
          >
            {/* ══════════════════════════════════════════════════════
                **ورقةٌ تُطبع وحدَها — لا لوحةٌ كاملةٌ على الورق**
                ══════════════════════════════════════════════════════

                (شكوى المالك ٢٠٢٦-٠٨-٠٨: «الملفُّ الذي يفتح عند الطباعة ما
                 له علاقةٌ بالمحتوى المطلوب أبداً».)

                **وقيس بمحاكاة وسيط الطباعة**: الضغطُ على «طباعة» في لوحة
                الإدارة كان يُخرج القائمةَ الجانبيّةَ والشريطَ وجدولَ الطلبات
                — **٥٠١ حرفاً لا حرفَ منها من الفاتورة.**

                **والسببُ أنّ اللوحةَ لا ورقةَ فيها أصلاً**: قاعدةُ الطباعة
                تُخفي كلَّ شيءٍ إلّا ما وُسم `data-print="sheet"`، **وشرطُها
                وجودُ موسومٍ في الصفحة.** فحيث لا ورقة لا إخفاء — وتُطبع
                الصفحةُ كما كانت.

                **وكانت هنا قائمةُ أصنافٍ لا ورقة.** والورقةُ موجودةٌ في
                لوحة الزبون منذ يوم — **فتُستعمل هي بعينها**، لا تُبنى ثانيةٌ
                تفترق عنها بعد شهر.

                **و`showSource` للعمليات**: اسمُ المتجر يُعرض للإدارة ولا
                يُعرض في نسخة الزبون. */}
            <Invoice order={order} showSource />
          </Modal>
        </span>
      )}
    </>
  );
}

