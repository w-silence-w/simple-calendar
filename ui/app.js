(() => {
  const SWATCH_COLORS = ["#22c55e", "#4d8eff", "#f59e0b", "#ec4899", "#a855f7", "#06b6d4"];
  const WEEKDAYS_CN = ["", "周一", "周二", "周三", "周四", "周五", "周六", "周日"];
  const WD_SHORT = ["", "一", "二", "三", "四", "五", "六", "日"];
  const ZODIAC_CLASS = {
    白羊座: "xz-aries",
    金牛座: "xz-taurus",
    双子座: "xz-gemini",
    巨蟹座: "xz-cancer",
    狮子座: "xz-leo",
    处女座: "xz-virgo",
    天秤座: "xz-libra",
    天蝎座: "xz-scorpio",
    射手座: "xz-sagittarius",
    摩羯座: "xz-capricorn",
    水瓶座: "xz-aquarius",
    双鱼座: "xz-pisces",
  };
  const QUICK_CITIES = [
    { source: "qq", name: "北京", province: "北京", city: "北京" },
    { source: "qq", name: "上海", province: "上海", city: "上海" },
    { source: "qq", name: "广州", province: "广东", city: "广州" },
    { source: "qq", name: "深圳", province: "广东", city: "深圳" },
    { source: "qq", name: "杭州", province: "浙江", city: "杭州" },
    { source: "qq", name: "成都", province: "四川", city: "成都" },
  ];

  const state = {
    today: null,
    settings: {
      theme: "system",
      accentColor: "system",
      takeoverTaskbarClock: true,
      enableHotkey: true,
      autostart: false,
      pinned: false,
      showSeconds: true,
      showCountdown: true,
      weatherEnabled: true,
      dashOrder: "weather_first",
      workCardStyle: "classic",
      workTimeFormat: "cn",
      weatherProvince: "",
      weatherCity: "",
      weatherCounty: "",
      agendaExpanded: false,
      workEnabled: true,
      workStart: "09:00",
      workEnd: "18:00",
      workRestMode: "double",
      workSingleRestDay: 7,
      workAltBigWeekAnchor: "2026-12-21",
      workCustomRestDays: [6, 7],
      workRespectHolidays: true,
      autoTimeSync: false,
      autoUpdate: true,
    },
    workToday: null,
    countdown: null,
    upcomingHolidays: [],
    countdowns: [],
    cdDraftDate: "",
    dpYear: new Date().getFullYear(),
    dpMonth: new Date().getMonth() + 1,
    tpTarget: null,
    tpHour: 9,
    tpMin: 0,
    ttpTarget: null,
    ttpHour: 9,
    ttpMin: 0,
    ctxDay: null,
    dayDetailOpen: false,
    almanacOpen: false,
    holidaysCollapsed: false,
    holidaysShowAll: false,
    qcdDate: "",
    qcdColor: SWATCH_COLORS[0],
    viewYear: new Date().getFullYear(),
    viewMonth: new Date().getMonth() + 1,
    selectedDate: "",
    monthData: null,
    subscriptions: [],
    weather: null,
    timeSync: null,
    systemTheme: { isDark: true, accent: "#2f64e8" },
    clockFormat: { preset: "default", shortDate: "", origShortDate: "", preview: "", showSeconds: false, secondsLiveSupported: false },
    appliedTaskbarSeconds: null,
    customAccentOpen: false,
    drawerTab: "settings",
    customAccentHex: "#e11d48",
    customAccentSaveTimer: null,
    clockTimer: null,
    update: null,
    updatePollTimer: null,
    version: "1.7.0",
    dismissedFestDate: "",
    festFxTimer: null,
    activeFestival: null,
    selectedColor: SWATCH_COLORS[0],
    pickerYear: new Date().getFullYear(),
    pickerMode: "month",
    pickerDecadeStart: Math.floor(new Date().getFullYear() / 10) * 10,
    expandedEventIds: new Set(),
    drawerOpen: false,
    drawerAnimSeq: 0,
    toastTimer: null,
    wheelLock: false,
  };

  const $ = (id) => document.getElementById(id);

  function localDateStr(d = new Date()) {
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, "0");
    const day = String(d.getDate()).padStart(2, "0");
    return `${y}-${m}-${day}`;
  }

  function parseDateStr(str) {
    const [y, m, d] = str.split("-").map(Number);
    return new Date(y, m - 1, d);
  }

  function mondayOf(d) {
    const cp = new Date(d.getFullYear(), d.getMonth(), d.getDate());
    const diff = (cp.getDay() + 6) % 7;
    cp.setDate(cp.getDate() - diff);
    return cp;
  }

  function escapeHtml(s) {
    return String(s || "")
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  }

  async function api(path, opts = {}) {
    const headers = {
      "X-App-Token": window.__APP_TOKEN__ || "",
      ...(opts.headers || {}),
    };
    if (opts.body && !headers["Content-Type"]) {
      headers["Content-Type"] = "application/json";
    }
    const resp = await fetch(path, { ...opts, headers });
    const text = await resp.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch { /* ignore */ }
    if (!resp.ok) {
      throw new Error((data && data.error) || `请求失败 (${resp.status})`);
    }
    return data;
  }

  function showToast(msg, isError = false) {
    const el = $("toast");
    el.textContent = msg;
    el.classList.toggle("error", isError);
    el.classList.remove("hidden");
    clearTimeout(state.toastTimer);
    state.toastTimer = setTimeout(() => el.classList.add("hidden"), 2500);
  }

  function updateClock() {
    const now = new Date();
    $("clockH").textContent = String(now.getHours()).padStart(2, "0");
    $("clockM").textContent = String(now.getMinutes()).padStart(2, "0");
    $("clockS").textContent = String(now.getSeconds()).padStart(2, "0");
    renderCountdownCard(now, true);
  }

  const ACCENT_PRESETS = {
    blue: "#2f64e8",
    teal: "#0d9488",
    amber: "#ea580c",
    violet: "#7c3aed",
  };
  const CUSTOM_ACCENT_CHIPS = ["#e11d48", "#ec4899", "#0284c7", "#10b981", "#d97706", "#4f46e5", "#059669", "#475569"];

  function isCustomHex(val) {
    return /^#[0-9a-fA-F]{6}$/.test(String(val || "").trim());
  }

  function hslToHex(h, s, l) {
    const hn = ((Number(h) % 360) + 360) % 360;
    const sn = Math.min(100, Math.max(0, Number(s))) / 100;
    const ln = Math.min(100, Math.max(0, Number(l))) / 100;
    const c = (1 - Math.abs(2 * ln - 1)) * sn;
    const x = c * (1 - Math.abs(((hn / 60) % 2) - 1));
    const m = ln - c / 2;
    let r = 0, g = 0, b = 0;
    if (hn < 60) { r = c; g = x; }
    else if (hn < 120) { r = x; g = c; }
    else if (hn < 180) { g = c; b = x; }
    else if (hn < 240) { g = x; b = c; }
    else if (hn < 300) { r = x; b = c; }
    else { r = c; b = x; }
    const toHex = (v) => Math.round((v + m) * 255).toString(16).padStart(2, "0");
    return `#${toHex(r)}${toHex(g)}${toHex(b)}`;
  }

  function hexToRgb(hex) {
    const h = String(hex || "").replace("#", "").trim();
    if (!/^[0-9a-fA-F]{6}$/.test(h)) return { r: 47, g: 100, b: 232 };
    return {
      r: parseInt(h.slice(0, 2), 16),
      g: parseInt(h.slice(2, 4), 16),
      b: parseInt(h.slice(4, 6), 16),
    };
  }

  function rgbToHsl(r, g, b) {
    r /= 255; g /= 255; b /= 255;
    const max = Math.max(r, g, b), min = Math.min(r, g, b);
    let h = 0, s = 0;
    const l = (max + min) / 2;
    if (max !== min) {
      const d = max - min;
      s = l > 0.5 ? d / (2 - max - min) : d / (max + min);
      switch (max) {
        case r: h = (g - b) / d + (g < b ? 6 : 0); break;
        case g: h = (b - r) / d + 2; break;
        default: h = (r - g) / d + 4; break;
      }
      h /= 6;
    }
    return { h: Math.round(h * 360), s: Math.round(s * 100), l: Math.round(l * 100) };
  }

  function hslToRgba(h, s, l, a = 1) {
    const hn = ((h % 360) + 360) % 360;
    const sn = Math.min(100, Math.max(0, s)) / 100;
    const ln = Math.min(100, Math.max(0, l)) / 100;
    const c = (1 - Math.abs(2 * ln - 1)) * sn;
    const x = c * (1 - Math.abs(((hn / 60) % 2) - 1));
    const m = ln - c / 2;
    let r = 0, g = 0, b = 0;
    if (hn < 60) { r = c; g = x; }
    else if (hn < 120) { r = x; g = c; }
    else if (hn < 180) { g = c; b = x; }
    else if (hn < 240) { g = x; b = c; }
    else if (hn < 300) { r = x; b = c; }
    else { r = c; b = x; }
    const R = Math.round((r + m) * 255);
    const G = Math.round((g + m) * 255);
    const B = Math.round((b + m) * 255);
    return a < 1 ? `rgba(${R}, ${G}, ${B}, ${a})` : `rgb(${R}, ${G}, ${B})`;
  }

  function resolveIsLight(themeVal) {
    if (themeVal === "light") return true;
    if (themeVal === "dark") return false;
    return !(state.systemTheme && state.systemTheme.isDark);
  }

  function applyAccentPalette(accentKey, isLight) {
    const sysHex = (state.systemTheme && state.systemTheme.accent) || ACCENT_PRESETS.blue;
    const customMode = isCustomHex(accentKey);
    const baseHex = customMode
      ? String(accentKey).trim().toLowerCase()
      : (accentKey && accentKey !== "system" && ACCENT_PRESETS[accentKey])
        ? ACCENT_PRESETS[accentKey]
        : sysHex;
    const { r, g, b } = hexToRgb(baseHex);
    const hsl = rgbToHsl(r, g, b);
    const root = document.documentElement.style;

    const mainL = isLight ? Math.min(54, Math.max(40, hsl.l)) : Math.min(64, Math.max(52, hsl.l + 4));
    const hiL = Math.min(72, mainL + 10);
    const loL = Math.max(30, mainL - 7);
    const satMin = customMode ? 14 : 42;
    const sat = Math.min(88, Math.max(satMin, hsl.s));
    const textL = isLight ? Math.min(44, Math.max(30, mainL - 10)) : Math.max(72, Math.min(82, mainL + 16));

    root.setProperty("--accent", hslToRgba(hsl.h, sat, mainL));
    root.setProperty("--accent-grad", `linear-gradient(145deg, ${hslToRgba(hsl.h, sat, hiL)} 0%, ${hslToRgba(hsl.h, sat, loL)} 100%)`);
    root.setProperty("--accent-glow", isLight ? `0 4px 12px ${hslToRgba(hsl.h, sat, mainL, 0.26)}` : `0 4px 12px ${hslToRgba(hsl.h, sat, loL, 0.36)}`);
    root.setProperty("--accent-soft", hslToRgba(hsl.h, sat, isLight ? mainL : 62, isLight ? 0.11 : 0.18));
    root.setProperty("--accent-text", hslToRgba(hsl.h, Math.min(90, sat + 4), textL));
    root.setProperty("--ambient-tint", hslToRgba(hsl.h, sat, 58, isLight ? 0.065 : 0.11));
    root.setProperty("--accent-card-glow", hslToRgba(hsl.h, sat, isLight ? 58 : 62, isLight ? 0.13 : 0.18));
    root.setProperty("--accent-card-border", hslToRgba(hsl.h, sat, isLight ? mainL : 65, isLight ? 0.19 : 0.24));
    root.setProperty("--accent-charge-from", hslToRgba(hsl.h, sat, isLight ? mainL : 62, isLight ? 0.14 : 0.22));
    root.setProperty("--accent-charge-to", hslToRgba(hsl.h, sat, isLight ? mainL : 62, isLight ? 0.28 : 0.40));

    const sysBtn = document.querySelector('#accentPicker .accent-swatch[data-accent="system"]');
    if (sysBtn) sysBtn.style.setProperty("--sw", sysHex);

    const activeKey = accentKey || "system";
    document.querySelectorAll("#accentPicker .accent-swatch").forEach((btn) => {
      if (btn.dataset.accent === "custom") {
        btn.classList.toggle("active", customMode);
        btn.classList.toggle("has-custom", customMode);
        if (customMode) {
          state.customAccentHex = baseHex;
          btn.style.setProperty("--sw", baseHex);
        } else {
          btn.style.removeProperty("--sw");
        }
        const ico = btn.querySelector(".as-custom-ico");
        if (ico) ico.textContent = customMode ? "✓" : "+";
      } else {
        btn.classList.toggle("active", btn.dataset.accent === activeKey);
      }
    });
  }

  function renderCustomAccentChips() {
    const box = $("capQuickChips");
    if (!box) return;
    if (box.children.length === 0) {
      for (const hex of CUSTOM_ACCENT_CHIPS) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "cap-chip";
        b.dataset.hex = hex;
        b.style.background = hex;
        b.style.setProperty("--chip-c", hex);
        b.title = hex.toUpperCase();
        b.addEventListener("click", () => {
          state.customAccentHex = hex;
          syncCustomAccentControls(hex);
          applyAccentPalette(hex, resolveIsLight(state.settings.theme));
          saveSettingsPatch({ accentColor: hex }).catch((err) => showToast(err.message, true));
        });
        box.appendChild(b);
      }
    }
    const cur = (state.customAccentHex || "").toLowerCase();
    box.querySelectorAll(".cap-chip").forEach((b) => {
      b.classList.toggle("active", b.dataset.hex === cur);
    });
  }

  function syncCustomAccentControls(hex) {
    const norm = isCustomHex(hex) ? hex.toLowerCase() : "#e11d48";
    state.customAccentHex = norm;
    const { r, g, b } = hexToRgb(norm);
    const hsl = rgbToHsl(r, g, b);
    if ($("capPreview")) $("capPreview").style.background = norm;
    if ($("capHueSlider")) $("capHueSlider").value = String(hsl.h);
    renderCustomAccentChips();
  }

  function openCustomAccentPanel() {
    const cur = state.settings.accentColor;
    const initHex = isCustomHex(cur) ? cur.toLowerCase() : state.customAccentHex;
    state.customAccentOpen = true;
    syncCustomAccentControls(initHex);
    $("customAccentPanel").classList.remove("hidden");
    if (!isCustomHex(cur)) {
      applyAccentPalette(initHex, resolveIsLight(state.settings.theme));
      saveSettingsPatch({ accentColor: initHex }).catch((err) => showToast(err.message, true));
    }
  }

  function closeCustomAccentPanel() {
    state.customAccentOpen = false;
    const panel = $("customAccentPanel");
    if (panel) panel.classList.add("hidden");
  }

  function scheduleCustomAccentSave(hex) {
    clearTimeout(state.customAccentSaveTimer);
    state.customAccentSaveTimer = setTimeout(() => {
      saveSettingsPatch({ accentColor: hex }).catch((err) => showToast(err.message, true));
    }, 180);
  }

  function applyTheme(theme) {
    const mode = (theme === "light" || theme === "dark") ? theme : "system";
    const isLight = resolveIsLight(mode);
    document.documentElement.setAttribute("data-theme", isLight ? "light" : "dark");
    $("themeIconSun").classList.toggle("hidden", isLight);
    $("themeIconMoon").classList.toggle("hidden", !isLight);
    document.querySelectorAll("#themeSegmented .seg-btn").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.themeVal === mode);
    });
    applyAccentPalette(state.settings.accentColor || "system", isLight);
  }

  function applyAgendaExpandedUI(expanded) {
    const card = $("agendaCard");
    card.classList.toggle("expanded", !!expanded);
    card.classList.toggle("collapsed", !expanded);
    $("agendaToggleText").textContent = expanded ? "收起" : "显示日程";
    $("agendaQuickAddBtn").classList.toggle("hidden", !!expanded);
    $("agendaLunar").classList.toggle("hidden", !expanded);
  }

  async function setAgendaExpanded(expanded, focusInput = false) {
    state.settings.agendaExpanded = !!expanded;
    applyAgendaExpandedUI(expanded);
    try {
      const saved = await api("/api/window/agenda", {
        method: "POST",
        body: JSON.stringify({ expanded: !!expanded }),
      });
      state.settings = saved;
    } catch (e) {
      showToast(e.message, true);
    }
    if (expanded && focusInput) {
      setTimeout(() => $("todoInput").focus(), 60);
    }
  }

  const FEST_FX_PALETTES = {
    snow: { glyphs: ["❄", "❅", "✦", "•"], colors: ["#e0f2fe", "#ffffff", "#bfdbfe", "#93c5fd"] },
    spark: { glyphs: ["✦", "✧", "●", "◆"], colors: ["#f59e0b", "#ef4444", "#fbbf24", "#fb7185"] },
    gold: { glyphs: ["✦", "✧", "★", "•"], colors: ["#f59e0b", "#fbbf24", "#fde68a", "#d97706"] },
    confetti: { glyphs: ["●", "■", "▲", "✦"], colors: ["#ef4444", "#f59e0b", "#22c55e", "#3b82f6", "#a855f7"] },
    love: { glyphs: ["♥", "♡", "✦"], colors: ["#f43f5e", "#fb7185", "#fda4af", "#ec4899"] },
    petal: { glyphs: ["✿", "❀", "✦"], colors: ["#f472b6", "#fb7185", "#fbcfe8", "#fda4af"] },
    leaf: { glyphs: ["🍃", "✦", "•"], colors: ["#22c55e", "#10b981", "#4ade80", "#86efac"] },
    halloween: { glyphs: ["✦", "◆", "●", "☾"], colors: ["#f97316", "#a855f7", "#fbbf24", "#fb923c"] },
  };

  function resolveFestivalEasterEgg(day) {
    if (!day) return null;
    const fests = Array.isArray(day.festivals) ? day.festivals : [];
    const has = (name) => fests.includes(name);
    const { month, day: d, lunarMonth, lunarDay, jieQi } = day;
    if (has("除夕")) return { icon: "lantern", fx: "spark", bg: "crimson", name: "除夕", greeting: "除夕团圆，岁岁平安" };
    if (has("春节") || (lunarMonth === "正月" && ["初一", "初二", "初三", "初四", "初五"].includes(lunarDay))) {
      return { icon: "lantern", fx: "spark", bg: "crimson", name: "春节", greeting: "新春快乐，万事胜意" };
    }
    if (has("元宵节") || (lunarMonth === "正月" && lunarDay === "十五")) {
      return { icon: "yuanxiao", fx: "gold", bg: "amber", name: "元宵节", greeting: "元宵喜乐，人月两团圆" };
    }
    if ((month === 12 && d === 24) || has("平安夜")) {
      return { icon: "santa-hat", fx: "snow", bg: "winter", name: "平安夜", greeting: "平安夜快乐，愿今夜安宁温暖" };
    }
    if ((month === 12 && d === 25) || has("圣诞节")) {
      return { icon: "santa-hat", fx: "snow", bg: "winter", name: "圣诞节", greeting: "圣诞快乐，愿今日温暖顺意" };
    }
    if ((month === 1 && d >= 1 && d <= 3) || has("元旦") || has("元旦节")) {
      return { icon: "spark-star", fx: "confetti", bg: "festive", name: "元旦", greeting: "元旦快乐，新年万事顺遂" };
    }
    if (has("端午节") || (lunarMonth === "五月" && lunarDay === "初五")) {
      return { icon: "zongzi", fx: "leaf", bg: "emerald", name: "端午节", greeting: "端午安康，粽享好时光" };
    }
    if (has("中秋节") || (lunarMonth === "八月" && lunarDay === "十五")) {
      return { icon: "full-moon", fx: "gold", bg: "amber", name: "中秋节", greeting: "中秋快乐，花好月圆人安康" };
    }
    if ((month === 10 && d >= 1 && d <= 3) || has("国庆节")) {
      return { icon: "red-star", fx: "spark", bg: "crimson", name: "国庆节", greeting: "国庆快乐，山河锦绣" };
    }
    if (jieQi === "清明" || has("清明节") || has("清明")) {
      return { icon: "sprout", fx: "leaf", bg: "emerald", name: "清明", greeting: "清明安康，踏青赏春好时节" };
    }
    if (jieQi === "冬至") {
      return { icon: "dumpling", fx: "snow", bg: "winter", name: "冬至", greeting: "冬至安康，记得吃饺子或汤圆" };
    }
    if ((month === 2 && d === 14) || has("情人节")) {
      return { icon: "heart", fx: "love", bg: "rose", name: "情人节", greeting: "情人节快乐，愿爱意常伴" };
    }
    if (has("七夕节") || (lunarMonth === "七月" && lunarDay === "初七")) {
      return { icon: "heart", fx: "love", bg: "rose", name: "七夕节", greeting: "七夕快乐，愿星河长明" };
    }
    if (has("龙头节") || (lunarMonth === "二月" && lunarDay === "初二")) {
      return { icon: "cloud", fx: "gold", bg: "amber", name: "龙抬头", greeting: "二月二龙抬头，鸿运当头" };
    }
    if ((month === 3 && d === 8) || has("妇女节")) {
      return { icon: "flower", fx: "petal", bg: "rose", name: "妇女节", greeting: "妇女节快乐，愿你自在闪耀" };
    }
    if ((month === 3 && d === 12) || has("植树节")) {
      return { icon: "sprout", fx: "leaf", bg: "emerald", name: "植树节", greeting: "植树节快乐，播撒一抹新绿" };
    }
    if ((month === 5 && d >= 1 && d <= 3) || has("劳动节")) {
      return { icon: "sunflower", fx: "gold", bg: "amber", name: "劳动节", greeting: "劳动节快乐，好好休息充充电" };
    }
    if ((month === 5 && d === 4) || has("青年节")) {
      return { icon: "spark-star", fx: "gold", bg: "amber", name: "青年节", greeting: "青年节快乐，永远热忱向前" };
    }
    if ((month === 6 && d === 1) || has("儿童节")) {
      return { icon: "balloon", fx: "confetti", bg: "festive", name: "儿童节", greeting: "儿童节快乐，愿童心永驻" };
    }
    if ((month === 7 && d === 1) || has("建党节")) {
      return { icon: "red-star", fx: "spark", bg: "crimson", name: "建党节", greeting: "七一快乐，初心如磐" };
    }
    if ((month === 8 && d === 1) || has("建军节")) {
      return { icon: "red-star", fx: "spark", bg: "crimson", name: "建军节", greeting: "八一建军节，致敬最可爱的人" };
    }
    if (has("中元节") || (lunarMonth === "七月" && lunarDay === "十五")) {
      return { icon: "lotus", fx: "gold", bg: "rose", name: "中元节", greeting: "中元安康，慎终追远" };
    }
    if ((month === 9 && d === 10) || has("教师节")) {
      return { icon: "flower", fx: "petal", bg: "rose", name: "教师节", greeting: "教师节快乐，感谢师恩如光" };
    }
    if (has("重阳节") || (lunarMonth === "九月" && lunarDay === "初九")) {
      return { icon: "sunflower", fx: "gold", bg: "amber", name: "重阳节", greeting: "重阳安康，登高望远岁岁好" };
    }
    if ((month === 10 && d === 31) || has("万圣节")) {
      return { icon: "pumpkin", fx: "halloween", bg: "spooky", name: "万圣节", greeting: "万圣节快乐，不给糖就捣蛋" };
    }
    if (has("腊八节") || (lunarMonth === "腊月" && lunarDay === "初八")) {
      return { icon: "lantern", fx: "gold", bg: "crimson", name: "腊八节", greeting: "腊八安康，过了腊八就是年" };
    }
    if (has("小年")) {
      return { icon: "lantern", fx: "spark", bg: "crimson", name: "小年", greeting: "小年纳福，年味渐浓" };
    }
    return null;
  }

  function festivalCalBgSVG(bg) {
    switch (bg) {
      case "winter":
        return `<svg viewBox="0 0 360 320" preserveAspectRatio="xMidYMid slice" fill="none" aria-hidden="true"><g transform="translate(322 44)" stroke="var(--fest-motif-a)" stroke-width="2" stroke-linecap="round"><path d="M0-28V28M-24.2-14L24.2 14M-24.2 14L24.2-14"/><path d="M-7-21L0-14L7-21M-7 21L0 14L7 21M-21-5L-12-7L-15-16M21 5L12 7L15 16M-15 16L-12 7L-21 5M15-16L12-7L21-5"/></g><g transform="translate(34 282)" stroke="var(--fest-motif-b)" stroke-width="1.8" stroke-linecap="round"><path d="M0-20V20M-17.3-10L17.3 10M-17.3 10L17.3-10"/></g><circle cx="282" cy="22" r="3" fill="var(--fest-motif-a)"/><circle cx="342" cy="96" r="2.4" fill="var(--fest-motif-b)"/><circle cx="72" cy="302" r="2.6" fill="var(--fest-motif-a)"/><circle cx="18" cy="236" r="2.2" fill="var(--fest-motif-b)"/><path d="M294 68l2.5 5.5 5.5 2.5-5.5 2.5-2.5 5.5-2.5-5.5-5.5-2.5 5.5-2.5Z" fill="var(--fest-motif-b)"/></svg>`;
      case "crimson":
        return `<svg viewBox="0 0 360 320" preserveAspectRatio="xMidYMid slice" fill="none" aria-hidden="true"><path d="M266 28c14-14 34-12 44 4 10-8 26-6 36 6 8 10 20 8 28 2" stroke="var(--fest-motif-a)" stroke-width="2.2" stroke-linecap="round"/><path d="M286 48c10-9 24-7 32 4 8-5 20-3 28 5" stroke="var(--fest-motif-b)" stroke-width="1.8" stroke-linecap="round"/><path d="M-12 276c14-12 30-10 42 4 10-8 24-6 34 6 10 10 24 8 34 0" stroke="var(--fest-motif-a)" stroke-width="2.2" stroke-linecap="round"/><path d="M318 82l3 6.5 6.5 3-6.5 3-3 6.5-3-6.5-6.5-3 6.5-3Z" fill="var(--fest-motif-b)"/><circle cx="256" cy="50" r="2.6" fill="var(--fest-motif-b)"/><circle cx="24" cy="252" r="2.6" fill="var(--fest-motif-b)"/></svg>`;
      case "amber":
        return `<svg viewBox="0 0 360 320" preserveAspectRatio="xMidYMid slice" fill="none" aria-hidden="true"><circle cx="326" cy="40" r="32" fill="var(--fest-motif-a)" opacity="0.55"/><circle cx="326" cy="40" r="42" stroke="var(--fest-motif-a)" stroke-width="1.2" stroke-dasharray="4 6"/><path d="M262 66c12-10 28-9 38 3 9-6 21-4 28 4" stroke="var(--fest-motif-b)" stroke-width="1.8" stroke-linecap="round"/><path d="M-8 288c14-10 28-8 38 4 10-6 22-4 30 5" stroke="var(--fest-motif-a)" stroke-width="1.8" stroke-linecap="round"/><path d="M44 260l2.8 6 6 2.8-6 2.8-2.8 6-2.8-6-6-2.8 6-2.8Z" fill="var(--fest-motif-a)"/><circle cx="272" cy="28" r="2.5" fill="var(--fest-motif-b)"/></svg>`;
      case "rose":
        return `<svg viewBox="0 0 360 320" preserveAspectRatio="xMidYMid slice" fill="none" aria-hidden="true"><g transform="translate(324 44)" fill="var(--fest-motif-a)"><ellipse cx="0" cy="-14" rx="7" ry="12"/><ellipse cx="13" cy="-4" rx="7" ry="12" transform="rotate(72 13 -4)"/><ellipse cx="8" cy="12" rx="7" ry="12" transform="rotate(144 8 12)"/><ellipse cx="-8" cy="12" rx="7" ry="12" transform="rotate(-144 -8 12)"/><ellipse cx="-13" cy="-4" rx="7" ry="12" transform="rotate(-72 -13 -4)"/></g><g transform="translate(32 284) scale(0.75)" fill="var(--fest-motif-b)"><ellipse cx="0" cy="-14" rx="7" ry="12"/><ellipse cx="13" cy="-4" rx="7" ry="12" transform="rotate(72 13 -4)"/><ellipse cx="8" cy="12" rx="7" ry="12" transform="rotate(144 8 12)"/><ellipse cx="-8" cy="12" rx="7" ry="12" transform="rotate(-144 -8 12)"/><ellipse cx="-13" cy="-4" rx="7" ry="12" transform="rotate(-72 -13 -4)"/></g><circle cx="282" cy="26" r="2.6" fill="var(--fest-motif-b)"/><circle cx="72" cy="298" r="2.6" fill="var(--fest-motif-a)"/></svg>`;
      case "emerald":
        return `<svg viewBox="0 0 360 320" preserveAspectRatio="xMidYMid slice" fill="none" aria-hidden="true"><path d="M358 4C334 16 312 36 296 66" stroke="var(--fest-motif-a)" stroke-width="1.8" stroke-linecap="round"/><path d="M330 22c-16-10-28-4-34 8 14 6 28 4 34-8ZM314 40c-2 16 6 24 18 28 4-14 0-24-18-28Z" fill="var(--fest-motif-a)"/><path d="M2 316c24-12 46-32 62-60" stroke="var(--fest-motif-b)" stroke-width="1.8" stroke-linecap="round"/><path d="M28 296c16 8 28 2 34-10-14-6-28-2-34 10ZM44 278c2-14-6-24-16-28-4 14 0 24 16 28Z" fill="var(--fest-motif-b)"/></svg>`;
      case "festive":
        return `<svg viewBox="0 0 360 320" preserveAspectRatio="xMidYMid slice" fill="none" aria-hidden="true"><path d="M320 22l4 9 9 4-9 4-4 9-4-9-9-4 9-4ZM286 58l2.5 5.5 5.5 2.5-5.5 2.5-2.5 5.5-2.5-5.5-5.5-2.5 5.5-2.5Z" fill="var(--fest-motif-b)"/><path d="M34 268l3.5 8 8 3.5-8 3.5-3.5 8-3.5-8-8-3.5 8-3.5Z" fill="var(--fest-motif-a)"/><circle cx="344" cy="84" r="4" fill="var(--fest-motif-a)"/><circle cx="272" cy="24" r="3" fill="var(--fest-motif-a)"/><circle cx="68" cy="296" r="3.5" fill="var(--fest-motif-b)"/><rect x="18" y="240" width="8" height="4" rx="2" transform="rotate(-28 22 242)" fill="var(--fest-motif-b)"/></svg>`;
      case "spooky":
        return `<svg viewBox="0 0 360 320" preserveAspectRatio="xMidYMid slice" fill="none" aria-hidden="true"><path d="M332 20a24 24 0 1 0 16 38 19 19 0 1 1-16-38Z" fill="var(--fest-motif-b)" opacity="0.85"/><path d="M0 248c32 0 58 26 58 58M0 272c20 0 36 16 36 36M0 248l52 68M0 264l38 52" stroke="var(--fest-motif-a)" stroke-width="1.3"/><path d="M286 30l2.5 5.5 5.5 2.5-5.5 2.5-2.5 5.5-2.5-5.5-5.5-2.5 5.5-2.5Z" fill="var(--fest-motif-a)"/><circle cx="72" cy="296" r="2.6" fill="var(--fest-motif-b)"/></svg>`;
      default:
        return "";
    }
  }

  function festivalCharmSVG(icon) {
    switch (icon) {
      case "santa-hat":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4.2 14.8C4.8 8.7 9.6 4.6 15.6 5.6c2.2.4 3.8 1.5 4.9 3.1-2.6-.7-4.8-.2-6.1 1.4 1.3 1.4 2.1 2.9 2.3 4.7Z" fill="#e11d48" stroke="#be123c" stroke-width="0.9" stroke-linejoin="round"/><path d="M6.4 12.8c1.1-3.4 3.8-5.4 7.4-5.7" fill="none" stroke="rgba(255,255,255,0.38)" stroke-width="1.2" stroke-linecap="round"/><rect x="2.6" y="13.8" width="15.2" height="4.2" rx="2.1" transform="rotate(-10 10.2 15.9)" fill="#f8fafc" stroke="#cbd5e1" stroke-width="0.9"/><circle cx="20.2" cy="9.4" r="2.3" fill="#f8fafc" stroke="#cbd5e1" stroke-width="0.9"/></svg>`;
      case "lantern":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 2.2v2.4M12 17.8v3.6M9.8 18.8l-.6 2.6M14.2 18.8l.6 2.6" stroke="#f59e0b" stroke-width="1.4" stroke-linecap="round"/><rect x="8.2" y="4.2" width="7.6" height="2" rx="0.8" fill="#d97706"/><rect x="8.4" y="16.4" width="7.2" height="2" rx="0.8" fill="#d97706"/><ellipse cx="12" cy="11.3" rx="6.6" ry="5.6" fill="#ef4444" stroke="#b91c1c" stroke-width="0.9"/><path d="M12 5.7c-2.2 1.8-2.2 9.4 0 11.2M12 5.7c2.2 1.8 2.2 9.4 0 11.2" fill="none" stroke="rgba(254,240,138,0.65)" stroke-width="0.9"/></svg>`;
      case "yuanxiao":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="11.8" r="6.8" fill="#fef3c7" stroke="#f59e0b" stroke-width="1.1"/><ellipse cx="10.2" cy="9.6" rx="2.6" ry="1.6" fill="#fffbeb" opacity="0.85"/><path d="M12 2.8v2.2M12 18.6v2.6" stroke="#ef4444" stroke-width="1.4" stroke-linecap="round"/><path d="M8.6 18.2h6.8" stroke="#d97706" stroke-width="1.4" stroke-linecap="round"/></svg>`;
      case "full-moon":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="7.2" fill="#fde047" stroke="#f59e0b" stroke-width="1.1"/><circle cx="9.6" cy="9.6" r="1.4" fill="#facc15"/><circle cx="14.5" cy="13.4" r="1.9" fill="#f59e0b" opacity="0.32"/><circle cx="10.4" cy="15.2" r="1.0" fill="#f59e0b" opacity="0.28"/></svg>`;
      case "zongzi":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 4 4.2 17.6c-.4.7.1 1.6.9 1.6h13.8c.8 0 1.3-.9.9-1.6Z" fill="#22c55e" stroke="#15803d" stroke-width="1.1" stroke-linejoin="round"/><path d="M8 11.4 16 14M10.2 7.8 14.5 18.8" fill="none" stroke="#fef3c7" stroke-width="1.25" stroke-linecap="round"/></svg>`;
      case "pumpkin":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 4.2c.2 1.8 0 2.7-.2 3.4" stroke="#16a34a" stroke-width="2" stroke-linecap="round"/><ellipse cx="12" cy="13.4" rx="8" ry="6.2" fill="#f97316" stroke="#c2410c" stroke-width="0.9"/><path d="M12 7.2c-2.2 2-2.2 10.4 0 12.4M12 7.2c2.2 2 2.2 10.4 0 12.4" fill="none" stroke="rgba(124,45,18,0.28)" stroke-width="0.9"/><path d="M8.5 12.8 10 11.3l1 1.5ZM13 12.8l1-1.5 1.5 1.5ZM9.2 15.8c1.6 1.2 4 1.2 5.6 0" fill="#fef08a" stroke="#fef08a" stroke-width="0.9" stroke-linejoin="round" stroke-linecap="round"/></svg>`;
      case "dumpling":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 15.6C4 10.2 7.6 6.8 12 6.8s8 3.4 8 8.8c0 1.4-1.2 2.2-2.8 2.2H6.8C5.2 17.8 4 17 4 15.6Z" fill="#fffbeb" stroke="#d97706" stroke-width="1.1" stroke-linejoin="round"/><path d="M7.5 10.8c1.4-1.6 2.9-2.2 4.5-2.2s3.1.6 4.5 2.2M9.5 7.4l.7 2.2M12 6.9v2.4M14.5 7.4l-.7 2.2" fill="none" stroke="#f59e0b" stroke-width="1" stroke-linecap="round"/></svg>`;
      case "heart":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 19.6S4.6 14.9 4.6 9.4A4.2 4.2 0 0 1 12 6.9a4.2 4.2 0 0 1 7.4 2.5c0 5.5-7.4 10.2-7.4 10.2Z" fill="#f43f5e" stroke="#be123c" stroke-width="0.9" stroke-linejoin="round"/><path d="M8 8.6a2 2 0 0 1 2.2-1.2" fill="none" stroke="rgba(255,255,255,0.55)" stroke-width="1.2" stroke-linecap="round"/></svg>`;
      case "flower":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><g fill="#f472b6" stroke="#db2777" stroke-width="0.7"><circle cx="12" cy="7.3" r="3.2"/><circle cx="16.5" cy="10.5" r="3.2"/><circle cx="14.8" cy="15.8" r="3.2"/><circle cx="9.2" cy="15.8" r="3.2"/><circle cx="7.5" cy="10.5" r="3.2"/></g><circle cx="12" cy="12" r="2.6" fill="#fde047" stroke="#eab308" stroke-width="0.7"/></svg>`;
      case "sprout":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20v-7.2" stroke="#16a34a" stroke-width="1.8" stroke-linecap="round"/><path d="M12 13.4c-4.6 0-6.8-2.4-6.8-6.4 4.2 0 6.8 2.2 6.8 6.4Z" fill="#4ade80" stroke="#15803d" stroke-width="1" stroke-linejoin="round"/><path d="M12 11.4c4.2 0 6.6-2 6.8-5.6-3.8-.1-6.4 1.8-6.8 5.6Z" fill="#22c55e" stroke="#15803d" stroke-width="1" stroke-linejoin="round"/></svg>`;
      case "sunflower":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="7.4" fill="#fbbf24" stroke="#d97706" stroke-width="0.9"/><path d="M12 3.8v2.2M12 18v2.2M3.8 12H6M18 12h2.2M6.2 6.2l1.6 1.6M16.2 16.2l1.6 1.6M17.8 6.2l-1.6 1.6M7.8 16.2l-1.6 1.6" stroke="#f59e0b" stroke-width="1.7" stroke-linecap="round"/><circle cx="12" cy="12" r="3.6" fill="#92400e"/></svg>`;
      case "balloon":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 16.2c-.3 1.8 1 2.8.5 4.8" fill="none" stroke="#64748b" stroke-width="1.2" stroke-linecap="round"/><ellipse cx="12" cy="9.6" rx="5.6" ry="6.4" fill="#38bdf8" stroke="#0284c7" stroke-width="1"/><path d="M10.2 6.8c.6-1 1.5-1.5 2.4-1.5" fill="none" stroke="rgba(255,255,255,0.65)" stroke-width="1.2" stroke-linecap="round"/><path d="M11 16l1-1.3 1 1.3Z" fill="#0284c7"/></svg>`;
      case "spark-star":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m12 3.2 2.4 5.7 6.1.6-4.6 4.1 1.4 6-5.3-3.1-5.3 3.1 1.4-6-4.6-4.1 6.1-.6Z" fill="#fbbf24" stroke="#d97706" stroke-width="1" stroke-linejoin="round"/></svg>`;
      case "red-star":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m12 3.2 2.4 5.7 6.1.6-4.6 4.1 1.4 6-5.3-3.1-5.3 3.1 1.4-6-4.6-4.1 6.1-.6Z" fill="#ef4444" stroke="#b91c1c" stroke-width="1" stroke-linejoin="round"/></svg>`;
      case "cloud":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6.8 17.5h10.8a3.8 3.8 0 0 0 .5-7.56A5.2 5.2 0 0 0 8 8.6a3.4 3.4 0 0 0-1.2 8.9Z" fill="#fde68a" stroke="#d97706" stroke-width="1.1" stroke-linejoin="round"/></svg>`;
      case "lotus":
        return `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 6c2 3.2 2.4 6.8 0 11-2.4-4.2-2-7.8 0-11Z" fill="#f9a8d4" stroke="#db2777" stroke-width="0.9"/><path d="M12 17c-4.2-.8-6.4-3.4-6.6-7.2 3.4.8 5.6 3.2 6.6 7.2ZM12 17c4.2-.8 6.4-3.4 6.6-7.2-3.4.8-5.6 3.2-6.6 7.2Z" fill="#f472b6" stroke="#db2777" stroke-width="0.9" stroke-linejoin="round"/></svg>`;
      default:
        return "";
    }
  }

  function clearFestivalFx() {
    if (state.festFxTimer !== null) {
      clearTimeout(state.festFxTimer);
      state.festFxTimer = null;
    }
    const layer = $("festFxLayer");
    if (layer) layer.innerHTML = "";
  }

  function triggerFestivalFx(fest) {
    if (!fest) return;
    const charm = $("festCharm");
    if (charm) {
      charm.classList.remove("is-pop");
      void charm.offsetWidth;
      charm.classList.add("is-pop");
      setTimeout(() => charm.classList.remove("is-pop"), 540);
    }
    showToast(fest.greeting);
    if (window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const layer = $("festFxLayer");
    if (!layer) return;
    clearFestivalFx();
    const pal = FEST_FX_PALETTES[fest.fx] || FEST_FX_PALETTES.gold;
    const frag = document.createDocumentFragment();
    for (let i = 0; i < 14; i++) {
      const p = document.createElement("span");
      p.className = "fest-particle";
      p.textContent = pal.glyphs[i % pal.glyphs.length];
      p.style.setProperty("--fx-x", `${6 + ((i * 7 + Math.random() * 6) % 88)}%`);
      p.style.setProperty("--fx-size", `${10 + Math.floor(Math.random() * 7)}px`);
      p.style.setProperty("--fx-color", pal.colors[i % pal.colors.length]);
      p.style.setProperty("--fx-dur", `${1500 + Math.floor(Math.random() * 700)}ms`);
      p.style.setProperty("--fx-delay", `${Math.floor(Math.random() * 340)}ms`);
      p.style.setProperty("--fx-drift", `${Math.floor((Math.random() - 0.5) * 48)}px`);
      p.style.setProperty("--fx-dist", `${280 + Math.floor(Math.random() * 190)}px`);
      p.style.setProperty("--fx-rot", `${Math.floor((Math.random() - 0.5) * 340)}deg`);
      frag.appendChild(p);
    }
    layer.appendChild(frag);
    state.festFxTimer = setTimeout(clearFestivalFx, 2400);
  }

  function renderFestivalEasterEgg() {
    const shell = $("app");
    const calBg = $("calFestBg");
    const charm = $("festCharm");
    const aboutCharm = $("aboutFestCharm");
    const t = state.today;
    const fest = resolveFestivalEasterEgg(t);
    const hidden = !fest || (t && state.dismissedFestDate === t.date);
    state.activeFestival = hidden ? null : fest;
    if (shell) {
      if (hidden) shell.removeAttribute("data-fest-bg");
      else if (shell.getAttribute("data-fest-bg") !== fest.bg) shell.setAttribute("data-fest-bg", fest.bg);
    }
    if (calBg) {
      if (hidden) {
        calBg.classList.add("hidden");
        calBg.removeAttribute("data-bg");
        calBg.innerHTML = "";
      } else {
        if (calBg.dataset.bg !== fest.bg) {
          calBg.dataset.bg = fest.bg;
          calBg.innerHTML = festivalCalBgSVG(fest.bg);
        }
        calBg.classList.remove("hidden");
      }
    }
    if (charm) {
      if (hidden) {
        charm.classList.add("hidden");
        charm.removeAttribute("data-icon");
        charm.innerHTML = "";
      } else {
        if (charm.dataset.icon !== fest.icon) {
          charm.dataset.icon = fest.icon;
          charm.innerHTML = festivalCharmSVG(fest.icon);
        }
        charm.title = `${fest.name}限定彩蛋 · 点击互动 / 右键今日隐藏`;
        charm.setAttribute("aria-label", `${fest.name}限定彩蛋`);
        charm.classList.remove("hidden");
      }
    }
    if (aboutCharm) {
      if (hidden) {
        aboutCharm.classList.add("hidden");
        aboutCharm.removeAttribute("data-icon");
        aboutCharm.innerHTML = "";
      } else {
        if (aboutCharm.dataset.icon !== fest.icon) {
          aboutCharm.dataset.icon = fest.icon;
          aboutCharm.innerHTML = festivalCharmSVG(fest.icon);
        }
        aboutCharm.classList.remove("hidden");
      }
    }
  }

  function renderHeader() {
    const t = state.today;
    if (t) {
      $("todaySub").textContent = `${t.year}年${t.month}月${t.day}日 · ${t.lunarMonth}${t.lunarDay}`;
    }
    $("clockSecWrap").classList.toggle("hidden", state.settings.showSeconds === false);
    const showCd = state.settings.showCountdown !== false;
    $("calCountdownPill").classList.toggle("hidden", !showCd);
    if (!showCd) { $("countdownPopover").classList.add("hidden"); syncPopoverBackdrop(); }
    $("pinBtn").classList.toggle("active", !!state.settings.pinned);
    $("pinBtn").title = state.settings.pinned ? "取消钉住" : "钉住窗口";
    renderFestivalEasterEgg();
  }

  function parseHMToMinutes(hm, fallback) {
    const m = /^(\d{1,2}):(\d{2})$/.exec(String(hm || "").trim());
    if (!m) return fallback;
    return Number(m[1]) * 60 + Number(m[2]);
  }

  function isNightNow(w) {
    const now = new Date();
    const nowMin = now.getHours() * 60 + now.getMinutes();
    const riseMin = parseHMToMinutes(w && w.sunrise, 6 * 60);
    const setMin = parseHMToMinutes(w && w.sunset, 18 * 60 + 30);
    if (riseMin >= setMin) return false;
    return nowMin < riseMin || nowMin >= setMin;
  }

  function resolveLiveWeatherIcon(w) {
    const icon = (w && w.icon) || "partly";
    if (!isNightNow(w)) return icon;
    if (icon === "sun") return "moon";
    if (icon === "partly") return "partly-night";
    return icon;
  }

  function weatherIconSVG(icon, size = 14) {
    switch (icon) {
      case "sun":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-linecap="round"><circle cx="12" cy="12" r="4.8" fill="rgba(251,191,36,0.34)" stroke="#f59e0b" stroke-width="1.8"/><path d="M12 2.2v2.1M12 19.7v2.1M4.4 4.4l1.5 1.5M18.1 18.1l1.5 1.5M2.2 12h2.1M19.7 12h2.1M4.4 19.6l1.5-1.5M18.1 5.9l1.5-1.5" stroke="#f59e0b" stroke-width="1.9"/></svg>`;
      case "moon":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-linecap="round" stroke-linejoin="round"><path d="M20.2 14.3A8.3 8.3 0 0 1 9.7 3.8a8.4 8.4 0 1 0 10.5 10.5Z" fill="rgba(253,224,71,0.22)" stroke="var(--weather-moon)" stroke-width="1.8"/><path d="M17.5 4.2v2.6M16.2 5.5h2.6" stroke="var(--weather-moon)" stroke-width="1.5"/><circle cx="20.2" cy="9.1" r=".8" fill="var(--weather-moon)"/></svg>`;
      case "partly":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="9.2" cy="9.2" r="3.6" fill="rgba(251,191,36,0.32)" stroke="#f59e0b"/><path d="M9.2 3.2v1.2M3.2 9.2h1.2M5 5l.9.9M13.4 5l-.9.9" stroke="#f59e0b" stroke-width="1.5"/><path d="M8.5 18.5h9a3.5 3.5 0 0 0 .4-6.98 4.8 4.8 0 0 0-9.1-1.1A3.2 3.2 0 0 0 8.5 18.5Z" fill="var(--bg-elevated)" stroke="var(--weather-cloud)"/></svg>`;
      case "partly-night":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M15.8 4.8a4.2 4.2 0 0 0-5.4 5.4 4.3 4.3 0 0 0 5.4-5.4Z" fill="rgba(253,224,71,0.24)" stroke="var(--weather-moon)"/><circle cx="19.3" cy="6.4" r=".8" fill="var(--weather-moon)"/><path d="M7.5 18.6h9.2a3.4 3.4 0 0 0 .35-6.78 4.65 4.65 0 0 0-8.85-1.08 3.1 3.1 0 0 0-.7 7.86Z" fill="var(--bg-elevated)" stroke="var(--weather-cloud)"/></svg>`;
      case "rain":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 14.5h10a3.5 3.5 0 0 0 .5-6.96 4.8 4.8 0 0 0-9.1-1.2A3.2 3.2 0 0 0 7 14.5Z" fill="var(--weather-cloud-fill)" stroke="var(--weather-rain)"/><path d="M8.6 17.5 7.5 20M12.6 17.5 11.5 20M16.6 17.5 15.5 20" stroke="#38bdf8" stroke-width="1.9"/></svg>`;
      case "heavy-rain":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 13.8h10a3.5 3.5 0 0 0 .5-6.96 4.8 4.8 0 0 0-9.1-1.2A3.2 3.2 0 0 0 7 13.8Z" fill="rgba(56,189,248,0.22)" stroke="var(--weather-rain)"/><path d="M7.6 16.5 6.2 20.4M11.2 16.5 9.8 20.4M14.8 16.5 13.4 20.4M18.2 16.5 16.8 20.4" stroke="#0ea5e9" stroke-width="1.9"/></svg>`;
      case "sleet":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 14.2h10a3.5 3.5 0 0 0 .5-6.96 4.8 4.8 0 0 0-9.1-1.2A3.2 3.2 0 0 0 7 14.2Z" fill="var(--weather-cloud-fill)" stroke="var(--weather-snow)"/><path d="M9.2 17.2 8 20.3M15.4 17.2 14.2 20.3" stroke="#38bdf8" stroke-width="1.8"/><circle cx="12" cy="18.8" r="1.2" fill="#a5b4fc"/><circle cx="17.8" cy="18.2" r="1.05" fill="#818cf8"/></svg>`;
      case "snow":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 14.3h10a3.5 3.5 0 0 0 .5-6.96 4.8 4.8 0 0 0-9.1-1.2A3.2 3.2 0 0 0 7 14.3Z" fill="rgba(165,180,252,0.18)" stroke="var(--weather-snow)"/><circle cx="8.6" cy="18.2" r="1.15" fill="#818cf8"/><circle cx="12.5" cy="20.1" r="1.25" fill="#a5b4fc"/><circle cx="16.2" cy="17.9" r="1.15" fill="#818cf8"/></svg>`;
      case "thunder":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M7 13.8h10a3.5 3.5 0 0 0 .5-6.96 4.8 4.8 0 0 0-9.1-1.2A3.2 3.2 0 0 0 7 13.8Z" fill="rgba(167,139,250,0.20)" stroke="var(--weather-thunder)"/><path d="m12.8 13.4-2.4 4.1h3.2l-1.9 3.9" stroke="#f59e0b" stroke-width="1.95"/></svg>`;
      case "dust":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-linecap="round"><path d="M3.5 9.5h11.5a2.2 2.2 0 1 0-2-3.2M3.5 14h14.8a2 2 0 1 1-1.8 2.9" stroke="var(--weather-dust)" stroke-width="1.8"/><circle cx="7.5" cy="18.6" r="1.1" fill="var(--weather-dust)"/><circle cx="11.6" cy="18.8" r=".95" fill="var(--weather-dust)"/><circle cx="19" cy="9.5" r="1" fill="var(--weather-dust)"/></svg>`;
      case "fog":
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke-linecap="round"><path d="M6.8 12.6h10.4a3 3 0 0 0 .4-5.96 4.2 4.2 0 0 0-8-1.05A2.75 2.75 0 0 0 6.8 12.6Z" fill="var(--weather-cloud-fill)" stroke="var(--weather-cloud)" stroke-width="1.65"/><path d="M4.5 16h15M6.5 19.3h11" stroke="var(--weather-cloud)" stroke-width="1.8" opacity=".82"/></svg>`;
      default:
        return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke="var(--weather-cloud)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M6.5 18h11a4 4 0 0 0 .4-7.98 5.4 5.4 0 0 0-10.3-1.35A3.6 3.6 0 0 0 6.5 18Z" fill="var(--weather-cloud-fill)"/></svg>`;
    }
  }

  function aqiShortName(name) {
    if (!name) return "";
    return name.replace("污染", "");
  }

  function updateDashLayout() {
    const showWeather = state.settings.weatherEnabled !== false;
    const showWork = state.settings.workEnabled !== false;
    $("weatherPill").classList.toggle("hidden", !showWeather);
    $("countdownCard").classList.toggle("hidden", !showWork);
    const row = $("dashRow");
    row.classList.toggle("hidden", !showWeather && !showWork);
    row.classList.toggle("single", (showWeather && !showWork) || (!showWeather && showWork));
    row.classList.toggle("swap-order", state.settings.dashOrder === "work_first");
  }

  function alertIconSVG(size = 11) {
    return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0Z"/><path d="M12 9v4M12 17h.01"/></svg>`;
  }

  function formatAlertTime(raw) {
    if (!raw) return "";
    const m = /^(\d{4})-(\d{2})-(\d{2})\s+(\d{2}:\d{2})/.exec(String(raw).trim());
    if (!m) return String(raw).trim();
    const datePart = `${m[1]}-${m[2]}-${m[3]}`;
    if (datePart === localDateStr()) return `今天 ${m[4]}`;
    return `${Number(m[2])}月${Number(m[3])}日 ${m[4]}`;
  }

  function formatClockHHMM(d) {
    return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  }

  function renderWeatherTimestamp() {
    const el = $("wpUpdated");
    if (!el) return;
    const w = state.weather;
    if (!w) {
      el.textContent = "等待获取天气数据";
      el.classList.remove("is-stale");
      return;
    }
    const parts = [];
    if (w.observeTime) {
      parts.push(`实况 ${formatAlertTime(w.observeTime).replace(/^今天\s+/, "")}`);
    }
    let stale = false;
    if (w.updatedAt && !String(w.updatedAt).startsWith("0001-")) {
      const dt = new Date(w.updatedAt);
      if (!Number.isNaN(dt.getTime())) {
        const diffMin = Math.floor((Date.now() - dt.getTime()) / 60000);
        let rel = "刚刚";
        if (diffMin >= 1 && diffMin < 60) rel = `${diffMin} 分钟前`;
        else if (diffMin >= 60 && diffMin < 1440) rel = `${Math.floor(diffMin / 60)} 小时前`;
        else if (diffMin >= 1440) rel = `${Math.floor(diffMin / 1440)} 天前`;
        if (diffMin >= 60) stale = true;
        const suffix = stale ? `${rel} · 建议刷新` : rel;
        const timeStr = localDateStr(dt) === localDateStr()
          ? formatClockHHMM(dt)
          : `${dt.getMonth() + 1}月${dt.getDate()}日 ${formatClockHHMM(dt)}`;
        parts.push(`更新于 ${timeStr}（${suffix}）`);
      }
    }
    el.textContent = parts.join(" · ") || "暂无更新时间";
    el.classList.toggle("is-stale", stale);
  }

  function formatHeroTempHTML(val) {
    if (val === null || val === undefined || !Number.isFinite(Number(val))) {
      return `--<span class="temp-unit">°C</span>`;
    }
    return `${Math.round(Number(val))}<span class="temp-unit">°C</span>`;
  }

  function renderWeather() {
    const enabled = state.settings.weatherEnabled !== false;
    const w = state.weather;
    const card = $("weatherPill");
    updateDashLayout();
    if (!enabled) {
      return;
    }

    const liveIconKey = w ? resolveLiveWeatherIcon(w) : "partly";
    const isHot = !!(w && w.temp >= 35);
    const alerts = (w && Array.isArray(w.alerts)) ? w.alerts : [];
    const topAlert = alerts.length > 0 ? alerts[0] : null;
    const alertCls = topAlert ? ` w-alert-${topAlert.level}` : "";
    card.className = `dash-card weather-card w-${liveIconKey}${isHot ? " w-hot" : ""}${alertCls}`;

    const pillAlertEl = $("weatherPillAlert");
    const pillAlertFullEl = $("weatherPillAlertFull");

    if (!w) {
      $("weatherPillIcon").innerHTML = weatherIconSVG("partly", 24);
      $("weatherPillTemp").innerHTML = formatHeroTempHTML(null);
      $("weatherPillText").textContent = "";
      $("weatherPillCity").textContent = "加载天气...";
      $("weatherPillRange").textContent = "";
      $("weatherPillAqi").className = "aqi-badge wc-aqi-dual hidden";
      $("weatherPillAqiFull").className = "aqi-badge hidden";
      if (pillAlertEl) pillAlertEl.className = "alert-badge hidden wc-alert-dual";
      if (pillAlertFullEl) pillAlertFullEl.className = "alert-badge hidden";
      $("weatherPillFeels").textContent = "";
      $("weatherPillStats").textContent = "";
      const alertsBox = $("wpAlerts");
      if (alertsBox) { alertsBox.innerHTML = ""; alertsBox.classList.add("hidden"); }
      renderWeatherTimestamp();
      return;
    }

    $("weatherPillIcon").innerHTML = weatherIconSVG(liveIconKey, 24);
    $("weatherPillTemp").innerHTML = formatHeroTempHTML(w.temp);
    $("weatherPillText").textContent = w.text || "";

    const todayStr = localDateStr();
    const todayForecast = (w.daily || []).find((x) => x.date === todayStr) || (w.daily || [])[0];
    $("weatherPillCity").textContent = w.city || "";
    $("weatherPillRange").textContent = todayForecast ? `${Math.round(todayForecast.tempMin)} - ${Math.round(todayForecast.tempMax)}°C` : "";

    const aqiEl = $("weatherPillAqi");
    const aqiFullEl = $("weatherPillAqiFull");
    if (w.aqi > 0 && w.aqiLevel > 0) {
      const aqiTxt = `${aqiShortName(w.aqiName)} ${w.aqi}`;
      aqiEl.className = topAlert
        ? `aqi-badge wc-aqi-dual aqi-${w.aqiLevel} hidden`
        : `aqi-badge wc-aqi-dual aqi-${w.aqiLevel}`;
      aqiEl.textContent = aqiTxt;
      aqiFullEl.className = `aqi-badge aqi-${w.aqiLevel}`;
      aqiFullEl.textContent = aqiTxt;
    } else {
      aqiEl.className = "aqi-badge wc-aqi-dual hidden";
      aqiFullEl.className = "aqi-badge hidden";
    }

    if (topAlert) {
      const shortLvl = String(topAlert.levelName || "").replace("色", "");
      const shortType = topAlert.type || "预警";
      const extra = alerts.length > 1 ? ` +${alerts.length - 1}` : "";
      const badgeHTML = `${alertIconSVG(10.5)}<span>${escapeHtml(shortType + shortLvl + extra)}</span>`;
      if (pillAlertEl) {
        pillAlertEl.className = `alert-badge wc-alert-dual alert-${topAlert.level}`;
        pillAlertEl.innerHTML = badgeHTML;
      }
      if (pillAlertFullEl) {
        pillAlertFullEl.className = `alert-badge alert-${topAlert.level}`;
        pillAlertFullEl.innerHTML = badgeHTML;
      }
    } else {
      if (pillAlertEl) pillAlertEl.className = "alert-badge hidden wc-alert-dual";
      if (pillAlertFullEl) pillAlertFullEl.className = "alert-badge hidden";
    }

    $("weatherPillFeels").textContent = Number.isFinite(w.feelsLike) ? `体感 ${Math.round(w.feelsLike)}°C` : "";
    const cardStats = [`湿度 ${w.humidity}%`];
    if (w.windDir && w.windPower) cardStats.push(`${w.windDir} ${w.windPower}级`);
    else if (w.windSpeed) cardStats.push(`风速 ${Math.round(w.windSpeed)} km/h`);
    $("weatherPillStats").textContent = cardStats.join(" · ");

    // Popover details
    const wpEl = $("weatherPopover");
    const isWpHidden = wpEl.classList.contains("hidden");
    wpEl.className = `popover weather-popover w-${liveIconKey}${isHot ? " w-hot" : ""}${alertCls}${isWpHidden ? " hidden" : ""}`;

    const alertsBox = $("wpAlerts");
    if (alertsBox) {
      alertsBox.innerHTML = "";
      if (alerts.length > 0) {
        alertsBox.classList.remove("hidden");
        alerts.forEach((al) => {
          const item = document.createElement("div");
          item.className = `wp-alert-card alert-${al.level || "yellow"}`;
          const head = document.createElement("button");
          head.type = "button";
          head.className = "wp-alert-head";
          const timeLbl = formatAlertTime(al.updateTime);
          head.innerHTML = `${alertIconSVG(13)}<span class="wp-alert-title">${escapeHtml(al.title || `${al.type || ""}${al.levelName || ""}预警`)}</span>${timeLbl ? `<span class="wp-alert-time">${escapeHtml(timeLbl)}</span>` : ""}${al.detail ? `<svg class="wp-alert-chev" viewBox="0 0 24 24" width="12" height="12" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="m6 9 6 6 6-6"/></svg>` : ""}`;
          item.appendChild(head);
          if (al.detail) {
            const detail = document.createElement("div");
            detail.className = "wp-alert-detail";
            detail.textContent = al.detail;
            item.appendChild(detail);
            head.addEventListener("click", (ev) => {
              ev.stopPropagation();
              item.classList.toggle("open");
            });
          } else {
            head.style.cursor = "default";
          }
          alertsBox.appendChild(item);
        });
      } else {
        alertsBox.classList.add("hidden");
      }
    }

    $("wpIcon").innerHTML = weatherIconSVG(liveIconKey, 26);
    $("wpTemp").innerHTML = formatHeroTempHTML(w.temp);
    $("wpCity").textContent = w.province && w.province !== w.city ? `${w.province} · ${w.city}` : w.city;
    $("wpDesc").textContent = Number.isFinite(w.feelsLike)
      ? `${w.text} · 体感 ${Math.round(w.feelsLike)}°C`
      : w.text;

    const wpAqi = $("wpAqiBadge");
    if (w.aqi > 0 && w.aqiLevel > 0) {
      wpAqi.className = `aqi-badge aqi-${w.aqiLevel}`;
      wpAqi.textContent = `${w.aqiName} ${w.aqi}`;
    } else {
      wpAqi.className = "aqi-badge hidden";
    }

    const windLabel = (w.windDir && w.windPower) ? w.windDir : "风速";
    const windVal = (w.windDir && w.windPower) ? `${w.windPower}级` : (w.windSpeed ? `${Math.round(w.windSpeed)} km/h` : "--");
    const thirdTile = w.pm25 > 0
      ? {
          icon: `<svg viewBox="0 0 24 24" width="11" height="11" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M9.5 4.5A2.5 2.5 0 1 1 12 7H3M17.5 8.5A2.5 2.5 0 1 1 20 11H3M14.5 19.5A2.5 2.5 0 1 0 17 17H3"/></svg>`,
          label: "PM2.5",
          val: `${w.pm25}`,
        }
      : {
          icon: `<svg viewBox="0 0 24 24" width="11" height="11" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 14.76V3.5a2.5 2.5 0 0 0-5 0v11.26a4.5 4.5 0 1 0 5 0Z"/></svg>`,
          label: "今日温差",
          val: todayForecast ? `${Math.round(todayForecast.tempMin)} - ${Math.round(todayForecast.tempMax)}°C` : "--",
        };
    $("wpStats").innerHTML = `
      <div class="wp-stat-tile">
        <span class="wp-stat-head"><svg viewBox="0 0 24 24" width="11" height="11" fill="none" stroke="#38bdf8" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 2.69l5.66 5.66a8 8 0 1 1-11.31 0z"/></svg>湿度</span>
        <span class="wp-stat-val">${w.humidity}%</span>
      </div>
      <div class="wp-stat-tile">
        <span class="wp-stat-head"><svg viewBox="0 0 24 24" width="11" height="11" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M17.7 7.7a2.5 2.5 0 1 1 1.8 4.3H2M9.6 4.6A2 2 0 1 1 11 8H2M12.6 19.4A2 2 0 1 0 14 16H2"/></svg>${escapeHtml(windLabel)}</span>
        <span class="wp-stat-val">${escapeHtml(windVal)}</span>
      </div>
      <div class="wp-stat-tile">
        <span class="wp-stat-head">${thirdTile.icon}${escapeHtml(thirdTile.label)}</span>
        <span class="wp-stat-val">${escapeHtml(thirdTile.val)}</span>
      </div>
    `;

    const sunBox = $("wpSun");
    if (sunBox) {
      if (w.sunrise && w.sunset) {
        $("wpSunrise").textContent = w.sunrise;
        $("wpSunset").textContent = w.sunset;
        sunBox.classList.remove("hidden");
      } else {
        sunBox.classList.add("hidden");
      }
    }

    const aqiLevelFromItem = (item) => {
      if (item.aqi > 0) {
        if (item.aqi <= 50) return 1;
        if (item.aqi <= 100) return 2;
        if (item.aqi <= 150) return 3;
        if (item.aqi <= 200) return 4;
        if (item.aqi <= 300) return 5;
        return 6;
      }
      const n = String(item.aqiName || "");
      if (n.includes("优")) return 1;
      if (n.includes("良")) return 2;
      if (n.includes("轻")) return 3;
      if (n.includes("中")) return 4;
      if (n.includes("重")) return 5;
      if (n.includes("严")) return 6;
      return 0;
    };

    const dailyBox = $("wpDaily");
    dailyBox.innerHTML = "";
    const dailyList = w.daily || [];
    let minAll = Infinity, maxAll = -Infinity;
    for (const item of dailyList) {
      const lo = Number(item.tempMin);
      const hi = Number(item.tempMax);
      if (Number.isFinite(lo) && lo < minAll) minAll = lo;
      if (Number.isFinite(hi) && hi > maxAll) maxAll = hi;
    }
    const span = Number.isFinite(minAll) && Number.isFinite(maxAll) ? Math.max(1, maxAll - minAll) : 1;

    dailyList.forEach((item, idx) => {
      const dt = parseDateStr(item.date);
      const wkMap = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
      const label = idx === 0 ? "今天" : idx === 1 ? "明天" : wkMap[dt.getDay()];
      const el = document.createElement("div");
      el.className = `wp-day${idx === 0 ? " is-today" : ""}`;
      const lo = Math.round(item.tempMin);
      const hi = Math.round(item.tempMax);
      const barLeft = Number.isFinite(minAll) ? ((item.tempMin - minAll) / span) * 100 : 0;
      const barWidth = Number.isFinite(minAll) ? Math.max(18, ((item.tempMax - item.tempMin) / span) * 100) : 100;
      const clampedLeft = Math.max(0, Math.min(100 - barWidth, barLeft));
      const lvl = aqiLevelFromItem(item);
      const aqiTiny = item.aqiName
        ? `<span class="wp-day-aqi${lvl > 0 ? ` aqi-${lvl}` : ""}">${escapeHtml(aqiShortName(item.aqiName))}</span>`
        : "";
      el.innerHTML = `
        <span class="wp-day-name">${label}</span>
        <span>${weatherIconSVG(item.icon, 20)}</span>
        <span class="wp-day-temp"><span class="wp-day-min">${lo}</span><span class="wp-day-sep"> - </span>${hi}°C</span>
        <div class="wp-temp-bar" aria-hidden="true"><div class="wp-temp-fill" style="left:${clampedLeft.toFixed(1)}%;width:${barWidth.toFixed(1)}%"></div></div>
        ${aqiTiny}
      `;
      dailyBox.appendChild(el);
    });

    const chips = $("wpQuickCities");
    chips.innerHTML = "";
    for (const c of QUICK_CITIES) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `wp-chip ${w.city === c.name ? "active" : ""}`;
      b.textContent = c.name;
      b.addEventListener("click", () => switchWeatherCity(c));
      chips.appendChild(b);
    }
    renderWeatherTimestamp();
  }

  function parseHMToSecs(hm) {
    const [h, m] = (hm || "09:00").split(":").map(Number);
    return (h || 0) * 3600 + (m || 0) * 60;
  }

  function formatHMS(sec) {
    if (sec < 0) sec = 0;
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    const s = Math.floor(sec % 60);
    return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
  }

  function getPinnedOrNearestCountdown() {
    const list = state.countdowns || [];
    const pinned = list.find((x) => x.pinned && !x.isPast);
    if (pinned) return { label: `距 ${pinned.name}`, days: pinned.daysUntil, isHoliday: false, name: pinned.name, isToday: pinned.daysUntil === 0, color: pinned.color || "var(--accent-text)" };
    if (state.countdown) {
      if (state.countdown.kind === "in_holiday") {
        return { label: `${state.countdown.name}假期`, days: state.countdown.dayIndex, total: state.countdown.totalDays, isHoliday: true, inHoliday: true, name: state.countdown.name, color: "var(--holiday)" };
      }
      return { label: `距 ${state.countdown.name}`, days: state.countdown.daysUntil, isHoliday: true, name: state.countdown.name, isToday: state.countdown.daysUntil === 0, color: "var(--holiday)" };
    }
    const nextCustom = list.find((x) => !x.isPast);
    if (nextCustom) {
      return { label: `距 ${nextCustom.name}`, days: nextCustom.daysUntil, isHoliday: false, name: nextCustom.name, isToday: nextCustom.daysUntil === 0, color: nextCustom.color || "var(--accent-text)" };
    }
    return null;
  }

  function getHeaderCountdowns(maxItems = 3) {
    const items = [];
    const seen = new Set();
    const pushItem = (it) => {
      if (!it || !it.name || seen.has(it.name) || items.length >= maxItems) return;
      seen.add(it.name);
      items.push(it);
    };

    const customs = (state.countdowns || []).filter((x) => !x.isPast);

    // 1. Pinned custom countdowns always appear first (sorted nearest first)
    const pinnedCustoms = customs.filter((x) => x.pinned).sort((a, b) => a.daysUntil - b.daysUntil);
    for (const c of pinnedCustoms) {
      pushItem({
        name: c.name,
        days: c.daysUntil,
        isToday: c.daysUntil === 0,
        color: c.color || "var(--accent-text)",
      });
    }

    // 2. Merge unpinned custom countdowns with statutory holidays and sort by daysUntil
    const candidates = [];
    for (const c of customs) {
      if (c.pinned) continue;
      candidates.push({
        name: c.name,
        days: c.daysUntil,
        isToday: c.daysUntil === 0,
        color: c.color || "var(--accent-text)",
        sortDays: c.daysUntil,
        inHoliday: false,
        tieOrder: 1,
      });
    }
    if (state.countdown) {
      if (state.countdown.kind === "in_holiday") {
        candidates.push({
          name: state.countdown.name,
          days: state.countdown.dayIndex,
          total: state.countdown.totalDays,
          inHoliday: true,
          color: "var(--holiday)",
          sortDays: -1,
          tieOrder: state.countdown.name === "除夕" ? 0 : state.countdown.name === "春节" ? 1 : 2,
        });
      } else {
        candidates.push({
          name: state.countdown.name,
          days: state.countdown.daysUntil,
          isToday: state.countdown.daysUntil === 0,
          inHoliday: false,
          color: "var(--holiday)",
          sortDays: state.countdown.daysUntil,
          tieOrder: state.countdown.name === "除夕" ? 0 : state.countdown.name === "春节" ? 1 : 2,
        });
      }
    }
    for (const h of state.upcomingHolidays || []) {
      if (h.daysUntil < 0) continue;
      candidates.push({
        name: h.name,
        days: h.daysUntil,
        isToday: h.daysUntil === 0,
        inHoliday: false,
        color: "var(--holiday)",
        sortDays: h.daysUntil,
        tieOrder: h.name === "除夕" ? 0 : h.name === "春节" ? 1 : 2,
      });
    }
    candidates.sort((a, b) => {
      if (a.sortDays !== b.sortDays) return a.sortDays - b.sortDays;
      if (a.inHoliday !== b.inHoliday) return a.inHoliday ? -1 : 1;
      return a.tieOrder - b.tieOrder;
    });
    for (const it of candidates) {
      pushItem(it);
    }
    return items;
  }

  function renderToolbarCountdown() {
    const items = getHeaderCountdowns(3);
    const pill = $("calCountdownPill");
    if (!pill) return;
    if (items.length === 0) {
      pill.innerHTML = `<span class="hcd-row"><span class="cal-cd-dot" style="background:var(--text-3)"></span><span class="hcd-text">添加倒数日</span></span>`;
      pill.title = "点击添加自定义倒数日或查看法定假期";
      return;
    }
    const tips = [];
    pill.innerHTML = items.map((it) => {
      const color = it.color || "var(--holiday)";
      const safeName = escapeHtml(it.name);
      let body = "";
      if (it.inHoliday) {
        body = `<span class="cal-cd-name" style="color:${color}">${safeName}</span> <span class="cal-cd-days">${it.days}/${it.total}</span>`;
        tips.push(`${it.name}假期 第 ${it.days}/${it.total} 天`);
      } else if (it.isToday) {
        body = `<span class="cal-cd-name" style="color:${color}">${safeName}</span> <span class="cal-cd-days">今天</span>`;
        tips.push(`${it.name} 就是今天`);
      } else {
        body = `距<span class="cal-cd-name" style="color:${color}">${safeName}</span>还有<span class="cal-cd-days">${it.days}</span>天`;
        tips.push(`距 ${it.name} 还有 ${it.days} 天`);
      }
      return `<span class="hcd-row"><span class="cal-cd-dot" style="background:${color}"></span><span class="hcd-text">${body}</span></span>`;
    }).join("");
    pill.title = `${tips.join("\n")}\n点击管理假期与倒数日`;
  }

  function formatShortDate(dateStr) {
    if (!dateStr) return "";
    const parts = dateStr.split("-").map(Number);
    if (parts.length !== 3) return dateStr;
    return `${parts[1]}月${parts[2]}日`;
  }

  function formatHolidayMeta(h) {
    if (!h) return "";
    const startLbl = formatShortDate(h.startDate);
    const parts = [startLbl];
    if (h.totalDays > 1 && h.endDate && h.endDate !== h.startDate) {
      const sP = h.startDate.split("-").map(Number);
      const eP = h.endDate.split("-").map(Number);
      const rangeLbl = sP[1] === eP[1] ? `${sP[1]}月${sP[2]}日–${eP[2]}日` : `${startLbl}–${eP[1]}月${eP[2]}日`;
      if (h.subNote) {
        parts[0] = startLbl;
        parts.push(h.subNote);
        parts.push(`休${h.totalDays}天`);
      } else {
        parts[0] = rangeLbl;
        parts.push(`休${h.totalDays}天`);
      }
    } else if (h.subNote) {
      parts.push(h.subNote);
    }
    return parts.join(" · ");
  }

  function cdIconSVG(kind) {
    const hourglassSVG = (anim) => `<svg class="cd-hourglass${anim ? " is-anim" : ""}" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="var(--accent-text)" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 3h13M5.5 21h13"/><path d="M7.2 3v3.2a4.8 4.8 0 0 0 4.8 4.8 4.8 4.8 0 0 0 4.8-4.8V3"/><path d="M7.2 21v-3.2a4.8 4.8 0 0 1 4.8-4.8 4.8 4.8 0 0 1 4.8 4.8V21"/><path class="hg-sand-top" d="M9.4 6.6h5.2L12 9.4Z" fill="var(--accent-text)" stroke="none"/><path class="hg-sand-bot" d="M9.4 17.4h5.2L12 14.6Z" fill="var(--accent-text)" stroke="none"/><circle class="hg-drop" cx="12" cy="11.5" r="0.95" fill="var(--accent-text)" stroke="none"/></svg>`;
    switch (kind) {
      case "work":
        return hourglassSVG(true);
      case "work-idle":
        return hourglassSVG(false);
      case "offwork":
        return `<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="var(--accent-text)" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="8.5"/><path d="m8.5 12.5 2.4 2.4 4.8-5"/></svg>`;
      default:
        return `<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="var(--festival)" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M8 3v3.5M16 3v3.5M3.5 10h17"/><circle cx="12" cy="15" r="1.6" fill="var(--festival)" stroke="none"/></svg>`;
    }
  }

  function setCardClass(el, cls) {
    if (el.className !== cls) el.className = cls;
  }

  function setCdBadge(text, tone) {
    const el = $("cdBadge");
    if (!text) {
      if (el.className !== "cd-pill hidden") el.className = "cd-pill hidden";
      if (el.textContent !== "") el.textContent = "";
      return;
    }
    const nextCls = `cd-pill ${tone || "tone-custom"}`;
    if (el.className !== nextCls) el.className = nextCls;
    if (el.textContent !== text) el.textContent = text;
  }

  function setCdIcon(iconEl, kind) {
    if (iconEl.dataset.iconKind !== kind) {
      iconEl.dataset.iconKind = kind;
      iconEl.innerHTML = cdIconSVG(kind);
    }
  }

  function formatChineseHMSHTML(remSec) {
    const h = Math.floor(remSec / 3600);
    const m = Math.floor((remSec % 3600) / 60);
    const s = remSec % 60;
    if (h > 0) {
      return `${h}<span class="cd-u">小时</span>${String(m).padStart(2, "0")}<span class="cd-u">分</span>${String(s).padStart(2, "0")}<span class="cd-u">秒</span>`;
    }
    if (m > 0) {
      return `${m}<span class="cd-u">分</span>${String(s).padStart(2, "0")}<span class="cd-u">秒</span>`;
    }
    return `${s}<span class="cd-u">秒</span>`;
  }

  function renderCountdownCard(now = new Date(), fromTick = false) {
    if (!fromTick) {
      renderToolbarCountdown();
      updateDashLayout();
    }

    const wt = state.workToday;
    const card = $("countdownCard");
    const iconEl = $("cdIcon");
    const cdMainValue = $("cdMainValue");
    const cdMainLabel = $("cdMainLabel");
    const subEl = $("cdSubText");
    const progWrap = $("workProgressWrap");
    const progBar = $("workProgressBar");
    const chargeBg = $("workChargeBg");
    const chargeFill = $("workChargeFill");
    const isCharge = state.settings.workCardStyle === "charge";
    const styleCls = isCharge ? " style-charge" : "";

    if (state.drawerOpen || !$("workPopover").classList.contains("hidden")) {
      $("wkHeroDesc").textContent = formatWorkSummary(state.settings);
    }

    if (!wt || !wt.enabled) {
      progWrap.classList.add("hidden");
      if (chargeBg) chargeBg.classList.add("hidden");
      delete cdMainValue.dataset.lastHtml;
      return;
    }

    if (wt.isWorkday) {
      const nowSec = now.getHours() * 3600 + now.getMinutes() * 60 + now.getSeconds();
      const startSec = parseHMToSecs(wt.workStart || "09:00");
      let endSec = parseHMToSecs(wt.workEnd || "18:00");
      if (endSec <= startSec) endSec = startSec + 3600;
      const ws = wt.workStart || "09:00";
      const we = wt.workEnd || "18:00";
      const todayMakeup = !!(state.countdown && state.countdown.nextWorkdayNote && state.countdown.nextWorkdayNote.startsWith("今日"));

      if (nowSec < startSec) {
        // Never show "距上班" before work hours
        setCardClass(card, (todayMakeup ? "dash-card countdown-card cd-makeup" : "dash-card countdown-card cd-working") + styleCls);
        setCdIcon(iconEl, "work-idle");
        delete cdMainValue.dataset.lastHtml;
        cdMainValue.textContent = ws;
        cdMainLabel.textContent = "开始工作";
        subEl.textContent = todayMakeup ? "今日调休上班" : "工作日";
        setCdBadge(todayMakeup ? "调休" : "", todayMakeup ? "tone-warn" : "");
        progWrap.classList.add("hidden");
        if (chargeBg) chargeBg.classList.add("hidden");
        return;
      }

      if (nowSec < endSec) {
        const remSec = endSec - nowSec;
        const isSoon = remSec <= 1800;
        const pct = Math.min(100, Math.max(0, ((nowSec - startSec) / (endSec - startSec)) * 100));
        const hasMakeupNote = !!(state.countdown && state.countdown.nextWorkdayNote);
        const isCnFmt = state.settings.workTimeFormat !== "colon";
        const fmtCls = isCnFmt ? (remSec >= 3600 ? " fmt-cn has-hours" : " fmt-cn") : "";
        setCardClass(card, (isSoon ? "dash-card countdown-card cd-soon" : (todayMakeup ? "dash-card countdown-card cd-makeup" : "dash-card countdown-card cd-working")) + " cd-prefix" + fmtCls + styleCls);
        setCdIcon(iconEl, "work");
        if (isCnFmt) {
          const html = formatChineseHMSHTML(remSec);
          if (cdMainValue.dataset.lastHtml !== html) {
            cdMainValue.dataset.lastHtml = html;
            cdMainValue.innerHTML = html;
          }
        } else {
          delete cdMainValue.dataset.lastHtml;
          cdMainValue.textContent = formatHMS(remSec);
        }
        if (isCharge && chargeFill && chargeBg) {
          chargeFill.style.width = `${pct.toFixed(1)}%`;
          chargeBg.classList.remove("hidden");
        } else if (chargeBg) {
          chargeBg.classList.add("hidden");
        }
        cdMainLabel.textContent = "距下班";
        progBar.style.width = `${pct.toFixed(1)}%`;
        progWrap.classList.remove("hidden");
        if (hasMakeupNote) {
          subEl.textContent = state.countdown.nextWorkdayNote;
          setCdBadge("调休", "tone-warn");
        } else {
          subEl.textContent = "今日进度";
          setCdBadge(`${Math.round(pct)}%`, "tone-work");
        }
        return;
      }

      setCardClass(card, "dash-card countdown-card cd-offwork cd-simple" + styleCls);
      setCdIcon(iconEl, "offwork");
      delete cdMainValue.dataset.lastHtml;
      cdMainValue.textContent = "已下班";
      cdMainLabel.textContent = "";
      progWrap.classList.add("hidden");
      if (chargeBg && chargeFill) {
        if (isCharge) {
          chargeFill.style.width = "100%";
          chargeBg.classList.remove("hidden");
        } else {
          chargeBg.classList.add("hidden");
        }
      }
      subEl.textContent = "";
      setCdBadge("", "");
      return;
    }

    // Rest day or statutory holiday
    progWrap.classList.add("hidden");
    if (chargeBg) chargeBg.classList.add("hidden");
    delete cdMainValue.dataset.lastHtml;
    setCardClass(card, "dash-card countdown-card cd-offwork cd-simple" + styleCls);
    setCdIcon(iconEl, "offwork");
    cdMainValue.textContent = "休息日";
    cdMainLabel.textContent = (wt.reason && wt.reason !== "今日休息" && wt.reason !== "休息日") ? wt.reason : "";
    subEl.textContent = "";
    setCdBadge("", "");
  }

  // --- Custom Frosted Time Picker ---

  function formatHM(h, m) {
    return `${String(h).padStart(2, "0")}:${String(m).padStart(2, "0")}`;
  }

  function closeTimePicker() {
    state.tpTarget = null;
    $("wkTimePicker").classList.add("hidden");
    $("wkStartBtn").classList.remove("active");
    $("wkEndBtn").classList.remove("active");
    positionWorkPopover();
  }

  function applyTimeSelection(h, m) {
    state.tpHour = h;
    state.tpMin = m;
    const hm = formatHM(h, m);
    $("tpPreview").textContent = hm;
    if (state.tpTarget === "start") {
      $("wkStartText").textContent = hm;
      updateWorkSettings({ workStart: hm });
    } else if (state.tpTarget === "end") {
      $("wkEndText").textContent = hm;
      updateWorkSettings({ workEnd: hm });
    }
    highlightTimePickerOptions();
  }

  function highlightTimePickerOptions() {
    document.querySelectorAll("#tpHours .tp-opt").forEach((b) => {
      b.classList.toggle("active", Number(b.dataset.val) === state.tpHour);
    });
    document.querySelectorAll("#tpMins .tp-opt").forEach((b) => {
      b.classList.toggle("active", Number(b.dataset.val) === state.tpMin);
    });
    document.querySelectorAll("#tpQuickMins .tp-qmin").forEach((b) => {
      b.classList.toggle("active", Number(b.dataset.min) === state.tpMin);
    });
  }

  function buildTimePickerLists() {
    const hBox = $("tpHours");
    if (hBox.children.length === 0) {
      for (let h = 0; h < 24; h++) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "tp-opt";
        b.dataset.val = String(h);
        b.textContent = String(h).padStart(2, "0");
        b.addEventListener("click", () => applyTimeSelection(h, state.tpMin));
        hBox.appendChild(b);
      }
    }
    const mBox = $("tpMins");
    if (mBox.children.length === 0) {
      for (let m = 0; m < 60; m++) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "tp-opt";
        b.dataset.val = String(m);
        b.textContent = String(m).padStart(2, "0");
        b.addEventListener("click", () => applyTimeSelection(state.tpHour, m));
        mBox.appendChild(b);
      }
    }
  }

  function scrollOptionToCenter(box, activeSelector) {
    const el = box.querySelector(activeSelector);
    if (!el) return;
    box.scrollTop = Math.max(0, el.offsetTop - box.clientHeight / 2 + el.clientHeight / 2);
  }

  function openTimePicker(target) {
    if (state.tpTarget === target && !$("wkTimePicker").classList.contains("hidden")) {
      closeTimePicker();
      return;
    }
    buildTimePickerLists();
    state.tpTarget = target;
    const raw = target === "start" ? (state.settings.workStart || "09:00") : (state.settings.workEnd || "18:00");
    const parts = raw.split(":").map(Number);
    state.tpHour = Number.isFinite(parts[0]) ? parts[0] : (target === "start" ? 9 : 18);
    state.tpMin = Number.isFinite(parts[1]) ? parts[1] : 0;

    $("tpTitle").textContent = target === "start" ? "选择上班时间" : "选择下班时间";
    $("tpPreview").textContent = formatHM(state.tpHour, state.tpMin);
    $("wkStartBtn").classList.toggle("active", target === "start");
    $("wkEndBtn").classList.toggle("active", target === "end");
    $("wkTimePicker").classList.remove("hidden");
    highlightTimePickerOptions();

    requestAnimationFrame(() => {
      scrollOptionToCenter($("tpHours"), ".tp-opt.active");
      scrollOptionToCenter($("tpMins"), ".tp-opt.active");
    });
    positionWorkPopover();
  }

  // --- Custom Frosted Mini Date Picker ---

  function updateCdDateButton() {
    const btn = $("cdDateBtn");
    const txt = $("cdDateText");
    if (!state.cdDraftDate) {
      btn.classList.add("placeholder");
      txt.textContent = "选择日期";
    } else {
      btn.classList.remove("placeholder");
      const [y, m, d] = state.cdDraftDate.split("-").map(Number);
      txt.textContent = `${y}年${m}月${d}日`;
    }
  }

  function closeDatePicker() {
    $("cdDatePicker").classList.add("hidden");
    $("cdDateBtn").classList.remove("active");
  }

  function renderDatePicker() {
    $("dpMonthLabel").textContent = `${state.dpYear}年 ${state.dpMonth}月`;
    const grid = $("dpGrid");
    grid.innerHTML = "";
    const first = new Date(state.dpYear, state.dpMonth - 1, 1);
    const offset = (first.getDay() + 6) % 7;
    const start = new Date(state.dpYear, state.dpMonth - 1, 1 - offset);
    const daysInMonth = new Date(state.dpYear, state.dpMonth, 0).getDate();
    const totalCells = Math.max(35, Math.ceil((offset + daysInMonth) / 7) * 7);
    const todayStr = localDateStr();

    for (let i = 0; i < totalCells; i++) {
      const dt = new Date(start.getFullYear(), start.getMonth(), start.getDate() + i);
      const ds = localDateStr(dt);
      const inCur = dt.getFullYear() === state.dpYear && dt.getMonth() + 1 === state.dpMonth;
      const b = document.createElement("button");
      b.type = "button";
      b.className = "dp-cell";
      if (!inCur) b.classList.add("out-month");
      if (ds === todayStr) b.classList.add("is-today");
      if (ds === state.cdDraftDate) b.classList.add("is-selected");
      b.textContent = String(dt.getDate());
      b.addEventListener("click", () => {
        state.cdDraftDate = ds;
        updateCdDateButton();
        closeDatePicker();
      });
      grid.appendChild(b);
    }
  }

  function openDatePicker() {
    const pop = $("cdDatePicker");
    if (!pop.classList.contains("hidden")) {
      closeDatePicker();
      return;
    }
    const base = state.cdDraftDate ? parseDateStr(state.cdDraftDate) : new Date(state.viewYear, state.viewMonth - 1, 1);
    state.dpYear = base.getFullYear();
    state.dpMonth = base.getMonth() + 1;
    renderDatePicker();
    $("cdDateBtn").classList.add("active");
    pop.classList.remove("hidden");
    requestAnimationFrame(() => {
      const cp = $("countdownPopover");
      cp.scrollTop = cp.scrollHeight;
    });
  }

  function formatWorkSummary(s) {
    if (s.workEnabled === false) {
      return "已关闭 · 开启后工作时段实时倒数";
    }
    const modeMap = { double: "双休", single: "单休", alt: "大小周", custom: "自定义" };
    const modeLbl = modeMap[s.workRestMode || "double"] || "双休";
    const styleLbl = s.workCardStyle === "charge" ? " · 充能" : "";
    return `${s.workStart || "09:00"}–${s.workEnd || "18:00"} · ${modeLbl}${styleLbl}`;
  }

  function needsExplorerRestartForSeconds(cf = state.clockFormat) {
    return !!cf && !cf.secondsLiveSupported && state.appliedTaskbarSeconds !== null && (!!cf.showSeconds !== state.appliedTaskbarSeconds);
  }

  function renderClockFormat() {
    const cf = state.clockFormat || { preset: "default", preview: "", showSeconds: false, secondsLiveSupported: false };
    document.querySelectorAll("#clockFmtSeg .seg-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.preset === cf.preset);
    });
    const desc = $("clockFmtDesc");
    if (desc) {
      desc.textContent = cf.preview ? `当前：${cf.preview}` : "原生系统格式";
    }
    const secToggle = $("optTaskbarSeconds");
    if (secToggle) {
      secToggle.checked = !!cf.showSeconds;
    }
    const restartBtn = $("restartExplorerBtn");
    if (restartBtn) {
      restartBtn.classList.toggle("hidden", !needsExplorerRestartForSeconds(cf));
    }
  }

  function renderWorkSettings() {
    const s = state.settings;
    const enabled = s.workEnabled !== false;
    const summary = formatWorkSummary(s);
    $("wkHeroDesc").textContent = summary;
    const wpkSub = $("wpkSub");
    if (wpkSub) wpkSub.textContent = summary;
    $("wkEnabled").checked = enabled;
    $("wkSummaryRow").classList.toggle("is-disabled", !enabled);
    const openBtn = $("wkOpenBtn");
    if (openBtn) openBtn.classList.toggle("hidden", !enabled);
    const cardStyle = s.workCardStyle === "charge" ? "charge" : "classic";
    document.querySelectorAll("#wpkStyleSeg .seg-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.style === cardStyle);
    });
    const timeFmt = s.workTimeFormat === "colon" ? "colon" : "cn";
    document.querySelectorAll("#wpkTimeFmtSeg .seg-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.fmt === timeFmt);
    });
    if (!enabled) {
      closeWorkPopover();
    }
    $("wkStartText").textContent = s.workStart || "09:00";
    $("wkEndText").textContent = s.workEnd || "18:00";
    $("wkRespectHol").checked = s.workRespectHolidays !== false;

    document.querySelectorAll("#wkPresets .wk-preset-chip").forEach((b) => {
      b.classList.toggle("active", b.dataset.start === (s.workStart || "09:00") && b.dataset.end === (s.workEnd || "18:00"));
    });

    const mode = s.workRestMode || "double";
    document.querySelectorAll("#wkRestModeSeg .seg-btn").forEach((b) => {
      b.classList.toggle("active", b.dataset.mode === mode);
    });
    $("wkSingleWrap").classList.toggle("hidden", mode !== "single");
    $("wkAltWrap").classList.toggle("hidden", mode !== "alt");
    $("wkCustomWrap").classList.toggle("hidden", mode !== "custom");

    // Single rest day buttons
    const singleBox = $("wkSingleDays");
    singleBox.innerHTML = "";
    for (let d = 1; d <= 7; d++) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `wk-day-btn ${(s.workSingleRestDay || 7) === d ? "active" : ""}`;
      b.textContent = WD_SHORT[d];
      b.addEventListener("click", () => updateWorkSettings({ workSingleRestDay: d }));
      singleBox.appendChild(b);
    }

    // Alt big/small week buttons
    const isBig = state.workToday ? !!state.workToday.isBigWeek : true;
    document.querySelectorAll("#wkAltCurrentSeg .seg-btn").forEach((b) => {
      b.classList.toggle("active", (b.dataset.big === "1") === isBig);
    });
    const altBox = $("wkAltDays");
    altBox.innerHTML = "";
    for (let d = 1; d <= 7; d++) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `wk-day-btn ${(s.workSingleRestDay || 7) === d ? "active" : ""}`;
      b.textContent = WD_SHORT[d];
      b.addEventListener("click", () => updateWorkSettings({ workSingleRestDay: d }));
      altBox.appendChild(b);
    }

    // Custom multi-select rest days
    const customBox = $("wkCustomDays");
    customBox.innerHTML = "";
    const curSet = new Set(s.workCustomRestDays || [6, 7]);
    for (let d = 1; d <= 7; d++) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `wk-day-btn ${curSet.has(d) ? "active" : ""}`;
      b.textContent = WD_SHORT[d];
      b.addEventListener("click", () => {
        const nextSet = new Set(curSet);
        if (nextSet.has(d)) nextSet.delete(d);
        else nextSet.add(d);
        updateWorkSettings({ workCustomRestDays: Array.from(nextSet).sort((a, b) => a - b) });
      });
      customBox.appendChild(b);
    }
    positionWorkPopover();
  }

  function renderCountdownPopover() {
    updateCdDateButton();

    // Upcoming statutory holidays + 除夕/春节 (default to within 100 days, collapsible)
    const holListBox = $("upcomingHolidaysList");
    holListBox.innerHTML = "";
    const allHolidays = (state.upcomingHolidays && state.upcomingHolidays.length > 0)
      ? state.upcomingHolidays
      : (state.countdown ? [state.countdown] : []);
    const nearHolidays = allHolidays.filter((h) => h.kind === "in_holiday" || h.daysUntil <= 100);
    const defaultHolidays = nearHolidays.length > 0 ? nearHolidays : allHolidays.slice(0, 1);
    const visibleHolidays = state.holidaysShowAll ? allHolidays : defaultHolidays;
    const extraCount = Math.max(0, allHolidays.length - defaultHolidays.length);

    const foldBtn = $("cpHolFoldBtn");
    if (foldBtn) {
      foldBtn.classList.toggle("collapsed", state.holidaysCollapsed);
      foldBtn.setAttribute("aria-expanded", String(!state.holidaysCollapsed));
    }
    const countEl = $("cpHolCount");
    if (countEl) {
      countEl.textContent = state.holidaysCollapsed ? `${defaultHolidays.length} 项` : String(visibleHolidays.length);
    }
    const moreBtn = $("cpHolMoreBtn");
    if (moreBtn) {
      const showMoreBtn = !state.holidaysCollapsed && extraCount > 0;
      moreBtn.classList.toggle("hidden", !showMoreBtn);
      if (showMoreBtn) {
        moreBtn.textContent = state.holidaysShowAll ? "仅看100天内" : `展开更多 (+${extraCount})`;
      }
    }
    holListBox.classList.toggle("hidden", state.holidaysCollapsed);

    visibleHolidays.forEach((h, hIdx) => {
      const row = document.createElement("button");
      row.type = "button";
      row.className = "cd-hol-row";
      if (h.name === "除夕") row.classList.add("is-eve");
      else if (h.name === "春节") row.classList.add("is-cny");
      if (h.kind === "in_holiday") row.classList.add("is-active");

      const bar = document.createElement("span");
      bar.className = "cd-hol-bar";

      const main = document.createElement("span");
      main.className = "cd-hol-main";
      const nm = document.createElement("span");
      nm.className = "cd-hol-name";
      nm.textContent = h.name;
      const meta = document.createElement("span");
      meta.className = "cd-hol-meta";
      meta.textContent = formatHolidayMeta(h);
      main.append(nm, meta);

      const pill = document.createElement("span");
      if (h.kind === "in_holiday") {
        pill.className = "cd-days-pill in-hol";
        pill.textContent = h.totalDays > 1 ? `第 ${h.dayIndex}/${h.totalDays} 天` : "就是今天";
      } else {
        pill.className = `cd-days-pill ${hIdx === 0 ? "nearest" : ""}`.trim();
        pill.textContent = h.daysUntil === 0 ? "就是今天" : `${h.daysUntil} 天`;
      }

      row.append(bar, main, pill);
      row.addEventListener("click", () => {
        if (h.startDate) {
          $("countdownPopover").classList.add("hidden");
          syncPopoverBackdrop();
          selectDate(h.startDate, true);
        }
      });
      holListBox.appendChild(row);
    });

    // Custom countdown list
    const listBox = $("customCountdownsList");
    listBox.innerHTML = "";
    const customs = state.countdowns || [];
    if (customs.length === 0) {
      const empty = document.createElement("div");
      empty.className = "cd-empty";
      empty.textContent = "暂无自定义倒数日，可在下方添加";
      listBox.appendChild(empty);
    }
    for (const it of customs) {
      const row = document.createElement("div");
      row.className = "cd-item";

      const dot = document.createElement("span");
      dot.className = "cd-dot";
      dot.style.background = it.color || "#4d8eff";

      const main = document.createElement("div");
      main.className = "cd-item-main";
      main.title = "点击跳转至该日期";
      const name = document.createElement("span");
      name.className = "cd-item-name";
      name.textContent = it.name;
      const dtLbl = document.createElement("span");
      dtLbl.className = "cd-item-date";
      dtLbl.textContent = it.yearly ? `${formatShortDate(it.targetDate)} · 每年重复` : it.targetDate;
      main.append(name, dtLbl);
      main.addEventListener("click", () => {
        $("countdownPopover").classList.add("hidden");
        syncPopoverBackdrop();
        selectDate(it.targetDate, true);
      });

      const days = document.createElement("span");
      days.className = `cd-days-pill ${it.isPast ? "past" : "custom"}`;
      days.textContent = it.daysUntil === 0 ? "今天" : it.isPast ? `已过 ${-it.daysUntil} 天` : `${it.daysUntil} 天`;

      const pinBtn = document.createElement("button");
      pinBtn.type = "button";
      pinBtn.className = `cd-mini-btn ${it.pinned ? "pinned" : ""}`;
      pinBtn.textContent = it.pinned ? "★" : "☆";
      pinBtn.title = it.pinned ? "取消置顶" : "置顶优先显示在卡片";
      pinBtn.addEventListener("click", async () => {
        try {
          state.countdowns = await api(`/api/countdowns/${it.id}`, {
            method: "PATCH",
            body: JSON.stringify({ pinned: !it.pinned }),
          });
          renderCountdownPopover();
          renderCountdownCard();
        } catch (e) { showToast(e.message, true); }
      });

      const delBtn = document.createElement("button");
      delBtn.type = "button";
      delBtn.className = "cd-mini-btn del";
      delBtn.textContent = "×";
      delBtn.title = "删除";
      delBtn.addEventListener("click", async () => {
        try {
          state.countdowns = await api(`/api/countdowns/${it.id}`, { method: "DELETE" });
          renderCountdownPopover();
          renderCountdownCard();
        } catch (e) { showToast(e.message, true); }
      });

      row.append(dot, main, days, pinBtn, delBtn);
      listBox.appendChild(row);
    }
  }

  async function updateWorkSettings(patch) {
    try {
      await saveSettingsPatch(patch);
      await refreshBootstrap();
      renderWorkSettings();
      renderCountdownCard();
    } catch (e) {
      showToast(e.message, true);
    }
  }

  function renderTimeSyncStatus() {
    const el = $("timeSyncDesc");
    const ts = state.timeSync;
    const privParts = [];
    if (ts && ts.isElevated) privParts.push("管理员模式（校时免弹窗）");
    else if (ts && ts.autoTaskInstalled) privParts.push("后台计划任务自动校时已启用");
    if (!ts || !ts.checkedAt || ts.checkedAt.startsWith("0001-")) {
      el.textContent = "联网后自动检测，可点击校准";
      el.title = privParts.join(" · ") || "支持阿里云 / 腾讯云 NTP 自动检测偏差";
      return;
    }
    if (ts.error) {
      el.textContent = "网络未连接，联网后将自动重试";
      el.title = [ts.error, ...privParts].filter(Boolean).join(" · ");
      return;
    }
    const off = ts.offsetMs || 0;
    const absOff = Math.abs(off);
    const srv = (ts.server || "").replace(":123", "");
    if (absOff <= 150) el.textContent = `时间精准 · 偏差 ${off >= 0 ? "+" : ""}${off}ms`;
    else if (off > 0) el.textContent = `本机偏慢 ${(absOff / 1000).toFixed(2)} 秒`;
    else el.textContent = `本机偏快 ${(absOff / 1000).toFixed(2)} 秒`;
    el.title = [srv ? `服务器：${srv}` : "", ...privParts].filter(Boolean).join(" · ");
  }

  function renderCalendar(animate = false) {
    const mv = state.monthData;
    if (!mv) return;
    $("monthTitle").textContent = `${mv.year}年 ${mv.month}月`;
    const refDay = mv.days.find((d) => d.inMonth && d.day === 15) || mv.days.find((d) => d.inMonth) || mv.days[0];
    $("monthLunarMeta").textContent = refDay ? `${refDay.ganZhiYear}${refDay.shengXiao}年 · ${refDay.lunarMonth}` : "";
    const todayStr = localDateStr();
    const isCurrentMonth = state.today && mv.year === state.today.year && mv.month === state.today.month;
    $("backTodayBtn").classList.toggle("hidden", isCurrentMonth && state.selectedDate === todayStr);

    const grid = $("daysGrid");
    grid.innerHTML = "";
    const frag = document.createDocumentFragment();
    for (const d of mv.days) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "day-cell";
      if (!d.inMonth) btn.classList.add("out-month");
      if (d.isWeekend) btn.classList.add("is-weekend");
      if (d.holiday && d.holiday.isOffDay) btn.classList.add("is-rest-day");
      if (d.isToday) btn.classList.add("is-today");
      if (d.date === state.selectedDate) btn.classList.add("is-selected");
      btn.dataset.date = d.date;

      if (d.holiday) {
        const badge = document.createElement("span");
        badge.className = `day-badge ${d.holiday.isOffDay ? "rest" : "work"}`;
        badge.textContent = d.holiday.isOffDay ? "休" : "班";
        btn.appendChild(badge);
      }

      const num = document.createElement("span");
      num.className = "day-num";
      num.textContent = d.day;
      btn.appendChild(num);

      const lbl = document.createElement("span");
      lbl.className = `day-label kind-${d.labelKind}`;
      lbl.textContent = d.label;
      btn.appendChild(lbl);

      const evCount = Array.isArray(d.events) ? d.events.length : 0;
      const activeTodoCount = Array.isArray(d.todos) ? d.todos.filter((t) => !t.done).length : 0;
      const totalItems = evCount + activeTodoCount;
      if (totalItems > 0) {
        const countBadge = document.createElement("span");
        countBadge.className = "day-count-badge";
        countBadge.textContent = totalItems > 9 ? "9+" : String(totalItems);
        btn.appendChild(countBadge);
      }

      btn.addEventListener("click", async (e) => {
        const wasSelected = d.date === state.selectedDate;
        const hasItems = (Array.isArray(d.events) && d.events.length > 0) || (Array.isArray(d.todos) && d.todos.length > 0);
        const shouldOpen = wasSelected || (!state.settings.agendaExpanded && hasItems);
        if (shouldOpen) e.stopPropagation();
        await selectDate(d.date, !d.inMonth);
        if (shouldOpen) openDayDetailPopover();
      });
      btn.addEventListener("contextmenu", (e) => {
        e.preventDefault();
        e.stopPropagation();
        openDayContextMenu(e, d, btn);
      });
      frag.appendChild(btn);
    }
    grid.appendChild(frag);
    if (animate) {
      grid.classList.remove("swap");
      void grid.offsetWidth;
      grid.classList.add("swap");
    }
  }

  function getSelectedDayObj() {
    if (!state.monthData) return null;
    return state.monthData.days.find((d) => d.date === state.selectedDate) || null;
  }

  function renderEventListInto(container, events) {
    container.innerHTML = "";
    for (const ev of events) {
      const card = document.createElement("div");
      card.className = "event-card";
      card.style.setProperty("--ev-color", ev.color || "var(--accent)");
      const top = document.createElement("div");
      top.className = "event-top";
      const tm = document.createElement("span");
      tm.className = "event-time";
      tm.textContent = ev.allDay ? "全天" : (ev.startTime || "—");
      const title = document.createElement("span");
      title.className = "event-title";
      title.textContent = ev.title;
      const tag = document.createElement("span");
      tag.className = "event-sub-tag";
      tag.textContent = ev.subscriptionName;
      top.append(tm, title, tag);
      card.appendChild(top);
      const hasDetail = !!(ev.location || ev.description || (ev.endTime && ev.endTime !== ev.startTime) || ev.multiDay);
      if (state.expandedEventIds.has(ev.id) && hasDetail) {
        const extra = document.createElement("div");
        extra.className = "event-extra";
        const lines = [];
        if (ev.multiDay) lines.push(`${ev.startDate} 至 ${ev.endDate}`);
        else if (!ev.allDay && ev.endTime) lines.push(`${ev.startTime} - ${ev.endTime}`);
        if (ev.location) lines.push(`📍 ${ev.location}`);
        if (ev.description) lines.push(ev.description);
        extra.textContent = lines.join("\n");
        card.appendChild(extra);
      }
      if (hasDetail) {
        card.addEventListener("click", () => {
          if (state.expandedEventIds.has(ev.id)) state.expandedEventIds.delete(ev.id);
          else state.expandedEventIds.add(ev.id);
          renderAgenda();
        });
      }
      container.appendChild(card);
    }
  }

  function renderTodoListInto(container, todos) {
    container.innerHTML = "";
    for (const t of todos) {
      const row = document.createElement("div");
      row.className = `todo-item ${t.done ? "done" : ""}`;
      const check = document.createElement("button");
      check.type = "button";
      check.className = "todo-check";
      if (t.done) check.innerHTML = `<svg viewBox="0 0 24 24" width="10" height="10" fill="none" stroke="currentColor" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"><path d="m20 6-11 11-5-5"/></svg>`;
      check.addEventListener("click", () => toggleTodoDone(t));
      row.appendChild(check);

      const content = document.createElement("div");
      content.className = "todo-content";
      if (t.time) {
        const tb = document.createElement("span");
        tb.className = "todo-time-badge";
        tb.textContent = t.time;
        content.appendChild(tb);
      }
      const txt = document.createElement("span");
      txt.className = "todo-text";
      txt.textContent = t.text;
      txt.title = "点击编辑";
      txt.addEventListener("click", () => startInlineEdit(content, txt, t));
      content.appendChild(txt);
      row.appendChild(content);

      const del = document.createElement("button");
      del.type = "button";
      del.className = "todo-del";
      del.textContent = "×";
      del.addEventListener("click", () => deleteTodo(t.id));
      row.appendChild(del);
      container.appendChild(row);
    }
  }

  function formatRelativeDayLabel(dateStr) {
    const now = new Date();
    const todayZero = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const targetZero = parseDateStr(dateStr);
    const diff = Math.round((targetZero - todayZero) / 86400000);
    if (diff === 0) return { text: "今天", isToday: true };
    if (diff === 1) return { text: "明天", isToday: false };
    if (diff === 2) return { text: "后天", isToday: false };
    if (diff === -1) return { text: "昨天", isToday: false };
    if (diff === -2) return { text: "前天", isToday: false };
    return { text: diff > 0 ? `${diff} 天后` : `${-diff} 天前`, isToday: false };
  }

  function renderDayDetailPopover() {
    const d = getSelectedDayObj();
    if (!d) return;
    const pop = $("dayDetailPopover");
    pop.classList.toggle("is-today", !!d.isToday);
    pop.classList.toggle("is-rest-day", !!(d.holiday && d.holiday.isOffDay));

    $("ddTitle").textContent = `${d.year}年${d.month}月${d.day}日 ${WEEKDAYS_CN[d.weekday] || ""}`.trim();
    $("ddTodayBtn").classList.toggle("hidden", !!d.isToday);

    const rel = formatRelativeDayLabel(d.date);
    const relEl = $("ddRelPill");
    relEl.textContent = rel.text;
    relEl.className = `dd-rel-pill${rel.isToday ? " is-today" : ""}`;

    $("ddLunar").textContent = `${d.ganZhiYear}${d.shengXiao}年 ${d.lunarMonth}${d.lunarDay}`;

    const strip = $("ddMetaStrip");
    strip.innerHTML = "";
    const addTag = (cls, text, iconHtml = "") => {
      const tag = document.createElement("span");
      tag.className = `dd-tag${cls ? ` ${cls}` : ""}`;
      if (iconHtml) {
        const iconSpan = document.createElement("span");
        iconSpan.style.display = "inline-flex";
        iconSpan.style.lineHeight = "0";
        iconSpan.innerHTML = iconHtml;
        tag.appendChild(iconSpan);
      }
      const txt = document.createElement("span");
      txt.textContent = text;
      tag.appendChild(txt);
      strip.appendChild(tag);
    };

    const holName = d.holiday ? d.holiday.name : "";
    if (d.holiday) {
      addTag(
        d.holiday.isOffDay ? "is-rest" : "is-work",
        d.holiday.isOffDay ? `${d.holiday.name} · 休` : `${d.holiday.name} · 班`,
      );
    }
    if (d.jieQi) {
      addTag("is-jieqi", `节气 · ${d.jieQi}`);
    }
    if (Array.isArray(d.festivals) && d.festivals.length > 0) {
      const seen = new Set();
      if (holName) seen.add(holName);
      for (const f of d.festivals) {
        if (!f || seen.has(f)) continue;
        seen.add(f);
        addTag("is-festival", f);
      }
    }
    if (state.settings.weatherEnabled !== false && state.weather && Array.isArray(state.weather.daily)) {
      const fc = state.weather.daily.find((item) => item && item.date === d.date);
      if (fc) {
        const tempTxt = `${Math.round(fc.tempMin)}–${Math.round(fc.tempMax)}°C`;
        addTag("is-weather", `${fc.text || ""} ${tempTxt}`.trim(), weatherIconSVG(fc.icon, 13));
      }
    }
    strip.classList.toggle("hidden", strip.children.length === 0);

    const events = d.events || [];
    const todos = d.todos || [];
    const activeTodoCount = todos.filter((t) => !t.done).length;
    const doneTodoCount = todos.length - activeTodoCount;

    $("ddEventsBlock").classList.toggle("hidden", events.length === 0);
    $("ddEventsCount").textContent = String(events.length);
    renderEventListInto($("ddEventsList"), events);

    $("ddTodosBlock").classList.toggle("hidden", todos.length === 0);
    $("ddTodosCount").textContent = doneTodoCount > 0 ? `${activeTodoCount}/${todos.length}` : String(todos.length);
    $("ddClearDoneBtn").classList.toggle("hidden", doneTodoCount === 0);
    renderTodoListInto($("ddTodosList"), todos);

    $("ddEmptyHint").classList.toggle("hidden", events.length > 0 || todos.length > 0);
  }

  function setDdTimeInputVisible(show) {
    $("ddTodoTime").classList.toggle("hidden", !show);
    $("ddTodoTimeToggle").classList.toggle("active", show);
    if (show) $("ddTodoTime").focus();
  }

  function syncPopoverBackdrop() {
    const anyOpen = !$("weatherPopover").classList.contains("hidden")
      || !$("countdownPopover").classList.contains("hidden")
      || !$("workPopover").classList.contains("hidden")
      || !$("dayDetailPopover").classList.contains("hidden")
      || !$("almanacPopover").classList.contains("hidden");
    $("popoverBackdrop").classList.toggle("hidden", !anyOpen);
  }

  function renderAlmanacPopover() {
    const d = getSelectedDayObj();
    if (!d || !d.almanac) return;
    const a = d.almanac;
    $("almSolarTitle").textContent = `${d.year}年${d.month}月${d.day}日 ${WEEKDAYS_CN[d.weekday] || ""}`.trim();
    $("almTodayBtn").classList.toggle("hidden", !!d.isToday);
    $("almLunarBig").textContent = `${d.lunarMonth}${d.lunarDay}`;
    $("almGanZhi").textContent = `${d.ganZhiYear}${d.shengXiao}年 · ${a.ganZhiMonth}月 · ${a.ganZhiDay}日`;

    const tags = $("almTags");
    tags.innerHTML = "";
    const addAlmTag = (text, cls = "") => {
      if (!text) return;
      const el = document.createElement("span");
      el.className = `alm-tag${cls ? ` ${cls}` : ""}`;
      el.textContent = text;
      tags.appendChild(el);
    };
    if (a.tianShenType) {
      const isGood = a.tianShenType === "黄道";
      addAlmTag(isGood ? "黄道吉日" : "黑道日", isGood ? "is-huangdao" : "is-heidao");
    }
    if (d.jieQi) addAlmTag(`节气 · ${d.jieQi}`, "is-accent");
    if (a.shuJiu) addAlmTag(a.shuJiu);
    if (a.fu) addAlmTag(a.fu);
    if (a.xingZuo) addAlmTag(a.xingZuo, ZODIAC_CLASS[a.xingZuo] || "");

    const renderYiJi = (container, items, fallback) => {
      container.innerHTML = "";
      const list = (Array.isArray(items) && items.length > 0) ? items : [fallback];
      for (const word of list) {
        const span = document.createElement("span");
        span.className = "alm-yiji-item";
        span.textContent = word;
        container.appendChild(span);
      }
    };
    renderYiJi($("almYiList"), a.yi, "诸事不宜");
    renderYiJi($("almJiList"), a.ji, "无");

    const grid = $("almStatGrid");
    grid.innerHTML = "";
    const addStat = (k, v, cls = "") => {
      if (!v) return;
      const box = document.createElement("div");
      box.className = "alm-stat-box";
      const kEl = document.createElement("span");
      kEl.className = "alm-stat-k";
      kEl.textContent = k;
      const vEl = document.createElement("span");
      vEl.className = `alm-stat-v${cls ? ` ${cls}` : ""}`;
      vEl.textContent = v;
      vEl.title = v;
      box.append(kEl, vEl);
      grid.appendChild(box);
    };
    addStat("冲煞", [a.chong, a.sha].filter(Boolean).join(" "));
    addStat("值神 · 建除", [a.tianShen, a.zhiXing ? `${a.zhiXing}日` : ""].filter(Boolean).join(" · "), a.tianShenType === "黄道" ? "is-good" : "");
    addStat("五行纳音", [a.naYin, a.wuHou].filter(Boolean).join(" · "));
    addStat("吉神方位", [a.posXi ? `喜${a.posXi}` : "", a.posCai ? `财${a.posCai}` : "", a.posFu ? `福${a.posFu}` : ""].filter(Boolean).join(" · "));

    const scCard = $("almShiChenCard");
    if (!Array.isArray(a.shiChen) || a.shiChen.length === 0) {
      scCard.classList.add("hidden");
    } else {
      scCard.classList.remove("hidden");
      const activeIdx = d.isToday ? Math.floor(((new Date().getHours() + 1) % 24) / 2) : -1;
      const nowEl = $("almShiChenNow");
      if (activeIdx >= 0 && a.shiChen[activeIdx]) {
        const cur = a.shiChen[activeIdx];
        nowEl.textContent = `当前 ${cur.zhi}时 · ${cur.ganZhi} (${cur.luck})`;
      } else {
        nowEl.textContent = "";
      }
      const scGrid = $("almShiChenGrid");
      scGrid.innerHTML = "";
      for (let i = 0; i < a.shiChen.length; i++) {
        const sc = a.shiChen[i];
        const isGood = sc.luck === "吉";
        const cell = document.createElement("div");
        cell.className = `alm-sc-cell${isGood ? " is-ji" : ""}${i === activeIdx ? " is-current" : ""}`;
        cell.title = `${sc.zhi}时 (${sc.range}点) · ${sc.ganZhi} · ${sc.tianShen}(${sc.luck})`;
        const top = document.createElement("div");
        top.className = "alm-sc-top";
        const zhiEl = document.createElement("span");
        zhiEl.className = "alm-sc-zhi";
        zhiEl.textContent = sc.zhi;
        const luckEl = document.createElement("span");
        luckEl.className = `alm-sc-luck ${isGood ? "is-good" : "is-bad"}`;
        luckEl.textContent = sc.luck;
        top.append(zhiEl, luckEl);
        const rangeEl = document.createElement("span");
        rangeEl.className = "alm-sc-range";
        rangeEl.textContent = sc.range;
        cell.append(top, rangeEl);
        scGrid.appendChild(cell);
      }
    }

    const pzEl = $("almPengZu");
    if (a.pengZu) {
      pzEl.textContent = `彭祖百忌 · ${a.pengZu}`;
      pzEl.classList.remove("hidden");
    } else {
      pzEl.classList.add("hidden");
    }
    if (state.almanacOpen && !$("almanacPopover").classList.contains("hidden")) {
      positionAlmanacPopover();
    }
  }

  function positionAlmanacPopover() {
    const pop = $("almanacPopover");
    if (!pop || pop.classList.contains("hidden")) return;
    const appRect = $("app").getBoundingClientRect();
    const maxH = Math.max(300, Math.round(appRect.height - 24));
    pop.style.maxHeight = `${maxH}px`;
    const h = Math.min(pop.offsetHeight || maxH, maxH);
    const topPx = Math.max(12, Math.round((appRect.height - h) / 2));
    pop.style.top = `${topPx}px`;
  }

  function openAlmanacPopover() {
    closeTodoTimePicker();
    closeTimePicker();
    closeYMPopover();
    closeDayContextMenu();
    closeDayDetailPopover();
    setWeatherCityPickerOpen(false);
    $("weatherPopover").classList.add("hidden");
    $("countdownPopover").classList.add("hidden");
    $("workPopover").classList.add("hidden");
    closeDatePicker();

    const pop = $("almanacPopover");
    state.almanacOpen = true;
    renderAlmanacPopover();
    pop.classList.remove("hidden");
    positionAlmanacPopover();
    syncPopoverBackdrop();
  }

  function closeAlmanacPopover() {
    state.almanacOpen = false;
    $("almanacPopover").classList.add("hidden");
    syncPopoverBackdrop();
  }

  async function stepPopupDay(delta) {
    closeTodoTimePicker();
    const dt = parseDateStr(state.selectedDate || localDateStr());
    dt.setDate(dt.getDate() + delta);
    await selectDate(localDateStr(dt), dt.getFullYear() !== state.viewYear || dt.getMonth() + 1 !== state.viewMonth);
  }

  function closeWorkPopover() {
    closeTimePicker();
    $("workPopover").classList.add("hidden");
    $("workPopover").classList.remove("above-drawer");
    $("popoverBackdrop").classList.remove("above-drawer");
    syncPopoverBackdrop();
  }

  function positionWorkPopover() {
    const pop = $("workPopover");
    if (!pop || pop.classList.contains("hidden")) return;
    const appRect = $("app").getBoundingClientRect();
    const maxH = Math.max(300, Math.round(appRect.height - 24));
    pop.style.maxHeight = `${maxH}px`;
    const h = Math.min(pop.offsetHeight || maxH, maxH);
    const topPx = Math.max(12, Math.round((appRect.height - h) / 2));
    pop.style.top = `${topPx}px`;
  }

  function openWorkPopover(fromDrawer = false) {
    closeTodoTimePicker();
    closeYMPopover();
    closeDayContextMenu();
    closeDayDetailPopover();
    closeAlmanacPopover();
    setWeatherCityPickerOpen(false);
    closeDatePicker();
    $("weatherPopover").classList.add("hidden");
    $("countdownPopover").classList.add("hidden");

    renderWorkSettings();
    const pop = $("workPopover");
    pop.classList.toggle("above-drawer", !!fromDrawer);
    $("popoverBackdrop").classList.toggle("above-drawer", !!fromDrawer);
    pop.classList.remove("hidden");
    positionWorkPopover();
    syncPopoverBackdrop();
  }

  function closeAllPopovers() {
    closeTodoTimePicker();
    closeTimePicker();
    closeDayDetailPopover();
    closeAlmanacPopover();
    setWeatherCityPickerOpen(false);
    closeDatePicker();
    $("weatherPopover").classList.add("hidden");
    $("countdownPopover").classList.add("hidden");
    $("workPopover").classList.add("hidden");
    $("workPopover").classList.remove("above-drawer");
    $("popoverBackdrop").classList.remove("above-drawer");
    syncPopoverBackdrop();
  }

  function openDayDetailPopover() {
    closeTodoTimePicker();
    closeTimePicker();
    closeYMPopover();
    closeDayContextMenu();
    closeAlmanacPopover();
    setWeatherCityPickerOpen(false);
    $("weatherPopover").classList.add("hidden");
    $("countdownPopover").classList.add("hidden");
    $("workPopover").classList.add("hidden");
    closeDatePicker();

    const dd = $("dayDetailPopover");
    const calRect = $("calendarSection").getBoundingClientRect();
    const appRect = $("app").getBoundingClientRect();
    const topPx = Math.round(calRect.top - appRect.top);
    const maxH = Math.max(260, Math.round(appRect.height - topPx - 12));
    dd.style.top = `${topPx}px`;
    dd.style.maxHeight = `${maxH}px`;

    state.dayDetailOpen = true;
    renderDayDetailPopover();
    dd.classList.remove("hidden");
    syncPopoverBackdrop();
  }

  function closeDayDetailPopover() {
    if (state.ttpTarget === "detail") closeTodoTimePicker();
    state.dayDetailOpen = false;
    $("dayDetailPopover").classList.add("hidden");
    $("ddTodoInput").value = "";
    $("ddTodoTime").value = "";
    setDdTimeInputVisible(false);
    syncPopoverBackdrop();
  }

  function renderAgenda() {
    const d = getSelectedDayObj();
    if (!d) return;
    $("agendaDate").textContent = `${d.month}月${d.day}日 ${WEEKDAYS_CN[d.weekday] || ""}`;

    let lunarDesc = `${d.ganZhiYear}${d.shengXiao}年 ${d.lunarMonth}${d.lunarDay}`;
    if (d.jieQi) lunarDesc += ` · ${d.jieQi}`;
    else if (d.festivals && d.festivals.length > 0) lunarDesc += ` · ${d.festivals[0]}`;
    $("agendaLunar").textContent = lunarDesc;

    const holBadge = $("agendaHolBadge");
    if (d.holiday) {
      holBadge.className = `agenda-hol-badge ${d.holiday.isOffDay ? "rest" : "work"}`;
      holBadge.textContent = d.holiday.isOffDay ? `${d.holiday.name} · 休` : `${d.holiday.name} · 班`;
    } else {
      holBadge.className = "agenda-hol-badge hidden";
    }

    const events = d.events || [];
    const todos = d.todos || [];
    const activeTodoCount = todos.filter((t) => !t.done).length;
    const doneTodoCount = todos.length - activeTodoCount;

    const badges = $("agendaSummaryBadges");
    badges.innerHTML = "";
    if (events.length === 0 && todos.length === 0) {
      const chip = document.createElement("span");
      chip.className = "summary-chip";
      chip.textContent = "暂无日程";
      badges.appendChild(chip);
    } else {
      if (events.length > 0) {
        const chip = document.createElement("span");
        chip.className = "summary-chip has-items";
        chip.textContent = `${events.length} 日程`;
        badges.appendChild(chip);
      }
      if (todos.length > 0) {
        const chip = document.createElement("span");
        chip.className = activeTodoCount > 0 ? "summary-chip has-items" : "summary-chip";
        chip.textContent = activeTodoCount > 0 ? `${activeTodoCount} 待办` : `已完成 ${doneTodoCount}`;
        badges.appendChild(chip);
      }
    }

    $("eventsBlock").classList.toggle("hidden", events.length === 0);
    $("eventsCount").textContent = events.length;
    renderEventListInto($("eventsList"), events);

    $("todosBlock").classList.toggle("hidden", todos.length === 0);
    $("todosCount").textContent = doneTodoCount > 0 ? `${activeTodoCount}/${todos.length}` : `${todos.length}`;
    $("clearDoneBtn").classList.toggle("hidden", doneTodoCount === 0);
    renderTodoListInto($("todosList"), todos);

    $("emptyDayHint").classList.toggle("hidden", events.length > 0 || todos.length > 0);
    if (state.dayDetailOpen && !$("dayDetailPopover").classList.contains("hidden")) {
      renderDayDetailPopover();
    }
    if (state.almanacOpen && !$("almanacPopover").classList.contains("hidden")) {
      renderAlmanacPopover();
    }
  }

  function startInlineEdit(_row, txtEl, todo) {
    const input = document.createElement("input");
    input.type = "text";
    input.className = "todo-edit-input";
    input.value = todo.text;
    input.maxLength = 160;
    txtEl.replaceWith(input);
    input.focus();
    input.select();

    let finished = false;
    const commit = async (save) => {
      if (finished) return;
      finished = true;
      const val = input.value.trim();
      if (save && val && val !== todo.text) {
        try {
          await api(`/api/todos/${todo.id}`, { method: "PATCH", body: JSON.stringify({ text: val }) });
          await loadMonth(state.viewYear, state.viewMonth);
          return;
        } catch (e) { showToast(e.message, true); }
      }
      renderAgenda();
    };
    input.addEventListener("blur", () => commit(true));
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); commit(true); }
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); commit(false); }
    });
  }

  async function toggleTodoDone(todo) {
    try {
      await api(`/api/todos/${todo.id}`, { method: "PATCH", body: JSON.stringify({ done: !todo.done }) });
      await loadMonth(state.viewYear, state.viewMonth);
    } catch (e) { showToast(e.message, true); }
  }

  async function deleteTodo(id) {
    try {
      await api(`/api/todos/${id}`, { method: "DELETE" });
      await loadMonth(state.viewYear, state.viewMonth);
    } catch (e) { showToast(e.message, true); }
  }

  async function clearCompletedTodos() {
    const d = getSelectedDayObj();
    if (!d || !d.todos) return;
    const done = d.todos.filter((t) => t.done);
    if (done.length === 0) return;
    try {
      for (const t of done) await api(`/api/todos/${t.id}`, { method: "DELETE" });
      await loadMonth(state.viewYear, state.viewMonth);
      showToast(`已清理 ${done.length} 条已完成待办`);
    } catch (e) { showToast(e.message, true); }
  }

  async function selectDate(dateStr, switchMonth = false) {
    state.selectedDate = dateStr;
    if (switchMonth) {
      const dt = parseDateStr(dateStr);
      await loadMonth(dt.getFullYear(), dt.getMonth() + 1, true);
      return;
    }
    renderCalendar(false);
    renderAgenda();
  }

  async function loadMonth(year, month, animate = false) {
    if (month < 1) { year--; month = 12; }
    if (month > 12) { year++; month = 1; }
    const changed = year !== state.viewYear || month !== state.viewMonth;
    state.viewYear = year;
    state.viewMonth = month;
    try {
      const mv = await api(`/api/month?year=${year}&month=${month}`);
      state.monthData = mv;
      if (mv.countdown) state.countdown = mv.countdown;
      if (!mv.days.some((d) => d.date === state.selectedDate)) {
        const todayStr = localDateStr();
        if (mv.days.some((d) => d.date === todayStr && d.inMonth)) state.selectedDate = todayStr;
        else state.selectedDate = `${year}-${String(month).padStart(2, "0")}-01`;
      }
      renderCalendar(animate || changed);
      renderAgenda();
      renderCountdownCard();
    } catch (e) { showToast(e.message, true); }
  }

  function renderSettingsControls() {
    const s = state.settings;
    $("optShowSeconds").checked = s.showSeconds !== false;
    $("optShowCountdown").checked = s.showCountdown !== false;
    $("optWeatherEnabled").checked = s.weatherEnabled !== false;
    const dashOrder = s.dashOrder === "work_first" ? "work_first" : "weather_first";
    const orderBtn = $("dashOrderBtn");
    if (orderBtn) {
      orderBtn.textContent = dashOrder === "work_first" ? "下班在左 ⇄" : "天气在左 ⇄";
      orderBtn.classList.toggle("hidden", !(s.weatherEnabled !== false && s.workEnabled !== false));
    }
    $("optTakeover").checked = !!s.takeoverTaskbarClock;
    $("optHotkey").checked = !!s.enableHotkey;
    $("optAutostart").checked = !!s.autostart;
    $("optAutoTimeSync").checked = !!s.autoTimeSync;
    $("optAutoUpdate").checked = s.autoUpdate !== false;
    applyTheme(s.theme);
    applyAgendaExpandedUI(!!s.agendaExpanded);
    renderHeader();
    renderWeather();
    renderWorkSettings();
    renderClockFormat();
    renderCountdownCard();
    renderTimeSyncStatus();
  }

  function formatRelTime(iso) {
    if (!iso) return "尚未同步";
    const dt = new Date(iso);
    const diffSec = Math.floor((Date.now() - dt.getTime()) / 1000);
    if (diffSec < 60) return "刚刚同步";
    if (diffSec < 3600) return `${Math.floor(diffSec / 60)} 分钟前`;
    if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} 小时前`;
    return `${dt.getMonth() + 1}月${dt.getDate()}日`;
  }

  function renderSwatches() {
    const box = $("colorSwatches");
    box.innerHTML = "";
    for (const c of SWATCH_COLORS) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `swatch ${state.selectedColor === c ? "active" : ""}`;
      btn.style.background = c;
      btn.addEventListener("click", () => { state.selectedColor = c; renderSwatches(); });
      box.appendChild(btn);
    }
  }

  function renderSubscriptions() {
    const list = $("subsList");
    const subs = state.subscriptions || [];
    $("subCount").textContent = subs.length;
    const entryDesc = $("subsEntryDesc");
    if (entryDesc) {
      if (subs.length === 0) {
        entryDesc.textContent = "";
        entryDesc.classList.add("hidden");
      } else {
        const totalEv = subs.reduce((acc, x) => acc + (x.eventCount || 0), 0);
        entryDesc.textContent = `已订阅 ${subs.length} 个 · ${totalEv} 条日程`;
        entryDesc.classList.remove("hidden");
      }
    }
    list.innerHTML = "";
    if (subs.length === 0) {
      list.innerHTML = `<div class="empty-hint">暂无订阅，可粘贴世界杯 / NBA / F1 等 .ics 链接</div>`;
      return;
    }
    for (const sub of subs) {
      const card = document.createElement("div");
      card.className = "sub-card";
      const top = document.createElement("div");
      top.className = "sub-card-top";
      const dot = document.createElement("span");
      dot.className = "sub-dot";
      dot.style.background = sub.color || "var(--accent)";
      const name = document.createElement("span");
      name.className = "sub-name";
      name.textContent = sub.name;
      const toggle = document.createElement("input");
      toggle.type = "checkbox";
      toggle.className = "toggle";
      toggle.checked = !!sub.enabled;
      toggle.style.transform = "scale(0.84)";
      toggle.addEventListener("change", async () => {
        try {
          await api(`/api/subscriptions/${sub.id}`, { method: "PATCH", body: JSON.stringify({ enabled: toggle.checked }) });
          sub.enabled = toggle.checked;
          await loadMonth(state.viewYear, state.viewMonth);
        } catch (e) { toggle.checked = !toggle.checked; showToast(e.message, true); }
      });
      top.append(dot, name, toggle);
      card.appendChild(top);
      const meta = document.createElement("div");
      meta.className = "sub-meta";
      meta.textContent = `${sub.eventCount || 0} 条日程 · ${formatRelTime(sub.lastSync)}`;
      card.appendChild(meta);
      if (sub.lastError) {
        const errEl = document.createElement("div");
        errEl.className = "sub-err";
        errEl.textContent = `同步异常：${sub.lastError}`;
        card.appendChild(errEl);
      }
      const actions = document.createElement("div");
      actions.className = "sub-actions";
      const syncBtn = document.createElement("button");
      syncBtn.type = "button";
      syncBtn.className = "sub-mini-btn";
      syncBtn.textContent = "刷新";
      syncBtn.addEventListener("click", async () => {
        syncBtn.disabled = true; syncBtn.textContent = "刷新中...";
        try {
          const res = await api(`/api/subscriptions/sync?id=${encodeURIComponent(sub.id)}`, { method: "POST" });
          state.subscriptions = res.subscriptions || state.subscriptions;
          renderSubscriptions();
          await loadMonth(state.viewYear, state.viewMonth);
          showToast("订阅已更新");
        } catch (e) { await refreshBootstrap(); showToast(e.message, true); }
      });
      const delBtn = document.createElement("button");
      delBtn.type = "button";
      delBtn.className = "sub-mini-btn del";
      delBtn.textContent = "删除";
      delBtn.addEventListener("click", async () => {
        try {
          await api(`/api/subscriptions/${sub.id}`, { method: "DELETE" });
          state.subscriptions = state.subscriptions.filter((x) => x.id !== sub.id);
          renderSubscriptions();
          await loadMonth(state.viewYear, state.viewMonth);
          showToast("已删除订阅");
        } catch (e) { showToast(e.message, true); }
      });
      actions.append(syncBtn, delBtn);
      card.appendChild(actions);
      list.appendChild(card);
    }
  }

  function prefersReducedMotion() {
    return !!(window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  }

  async function openDrawer(tab = "settings") {
    const seq = ++state.drawerAnimSeq;
    state.drawerOpen = true;
    switchDrawerTab(tab, false);
    const app = $("app");
    const dr = $("drawer");
    app.classList.add("drawer-active");
    if (!state.settings.agendaExpanded) {
      await api("/api/window/drawer", { method: "POST", body: JSON.stringify({ open: true }) }).catch(() => {});
    }
    if (seq !== state.drawerAnimSeq || !state.drawerOpen) return;
    requestAnimationFrame(() => {
      if (seq !== state.drawerAnimSeq || !state.drawerOpen) return;
      requestAnimationFrame(() => {
        if (seq !== state.drawerAnimSeq || !state.drawerOpen) return;
        dr.classList.add("open");
        dr.setAttribute("aria-hidden", "false");
      });
    });
  }

  async function closeDrawer(instant = false) {
    const seq = ++state.drawerAnimSeq;
    closeTimePicker();
    closeCustomAccentPanel();
    state.drawerOpen = false;
    const app = $("app");
    const dr = $("drawer");
    if (instant) {
      dr.classList.add("no-anim");
      app.classList.add("no-drawer-anim");
      dr.classList.remove("open");
      dr.setAttribute("aria-hidden", "true");
      app.classList.remove("drawer-active");
      $("tabSettings").scrollTop = 0;
      void dr.offsetWidth;
      dr.classList.remove("no-anim");
      app.classList.remove("no-drawer-anim");
      if (!document.hidden) {
        api("/api/window/drawer", { method: "POST", body: JSON.stringify({ open: false }) }).catch(() => {});
      }
      return;
    }

    const needsShrink = !state.settings.agendaExpanded;
    dr.classList.remove("open");
    dr.setAttribute("aria-hidden", "true");

    if (!needsShrink) {
      app.classList.remove("drawer-active");
      api("/api/window/drawer", { method: "POST", body: JSON.stringify({ open: false }) }).catch(() => {});
      setTimeout(() => {
        if (seq === state.drawerAnimSeq && !state.drawerOpen) {
          $("tabSettings").scrollTop = 0;
        }
      }, 180);
      return;
    }

    const waitMs = prefersReducedMotion() ? 0 : 155;
    if (waitMs > 0) {
      await new Promise((r) => setTimeout(r, waitMs));
      if (seq !== state.drawerAnimSeq || state.drawerOpen) return;
    }
    $("tabSettings").scrollTop = 0;
    await api("/api/window/drawer", { method: "POST", body: JSON.stringify({ open: false }) }).catch(() => {});
    if (seq !== state.drawerAnimSeq || state.drawerOpen) return;
    requestAnimationFrame(() => {
      if (seq !== state.drawerAnimSeq || state.drawerOpen) return;
      app.classList.remove("drawer-active");
    });
  }

  function setWeatherCityPickerOpen(open) {
    const box = $("wpCityPicker");
    const btn = $("wpCityBtn");
    const details = $("wpDetails");
    if (!box || !btn) return;
    box.classList.toggle("hidden", !open);
    if (details) details.classList.toggle("hidden", !!open);
    btn.classList.toggle("open", !!open);
    btn.setAttribute("aria-expanded", String(!!open));
    if (!open) {
      $("wpResults").classList.add("hidden");
      $("wpSearchInput").value = "";
    } else {
      setTimeout(() => $("wpSearchInput").focus(), 40);
    }
  }

  function resetToDefaultView(instant = false) {
    state.expandedEventIds.clear();
    state.holidaysShowAll = false;
    closeQuickCountdownModal();
    closeDayContextMenu();
    closeAllPopovers();
    closeTimePicker();
    $("ymPopover").classList.add("hidden");
    $("monthPickerBtn").classList.remove("open");
    state.pickerMode = "month";
    if (state.drawerOpen) closeDrawer(instant);
    if (!state.update || state.update.state !== "restarting") {
      closeUpdateModal();
    }

    const now = new Date();
    const nowStr = localDateStr(now);
    const curY = now.getFullYear();
    const curM = now.getMonth() + 1;
    if (state.viewYear !== curY || state.viewMonth !== curM || state.selectedDate !== nowStr) {
      state.selectedDate = nowStr;
      loadMonth(curY, curM, false);
    }
  }

  function switchDrawerTab(tab, animate = true) {
    const next = tab === "subs" ? "subs" : "settings";
    const changed = state.drawerTab !== next;
    state.drawerTab = next;
    const isSubs = next === "subs";
    const settingsEl = $("tabSettings");
    const subsEl = $("tabSubs");
    settingsEl.classList.remove("sub-enter-right", "sub-enter-left");
    subsEl.classList.remove("sub-enter-right", "sub-enter-left");
    settingsEl.classList.toggle("hidden", isSubs);
    subsEl.classList.toggle("hidden", !isSubs);
    $("drawerTitle").textContent = isSubs ? "日历订阅" : "设置";
    $("drawerBackText").textContent = isSubs ? "设置" : "返回";
    if (isSubs) subsEl.scrollTop = 0;
    if (animate && changed) {
      const target = isSubs ? subsEl : settingsEl;
      void target.offsetWidth;
      target.classList.add(isSubs ? "sub-enter-right" : "sub-enter-left");
    }
  }

  function closeYMPopover() {
    $("ymPopover").classList.add("hidden");
    $("monthPickerBtn").classList.remove("open");
    state.pickerMode = "month";
  }

  function renderYMPopover() {
    state.pickerYear = Math.min(2100, Math.max(1901, state.pickerYear));
    const now = new Date();
    const curY = now.getFullYear();
    const curM = now.getMonth() + 1;
    const box = $("ymMonths");
    box.innerHTML = "";
    const modeBtn = $("ymModeBtn");

    if (state.pickerMode === "year") {
      const start = Math.max(1900, Math.min(2100, state.pickerDecadeStart));
      state.pickerDecadeStart = start;
      $("ymYearLabel").textContent = `${start} - ${start + 9}年`;
      $("ymPrevYear").title = "上十年";
      $("ymNextYear").title = "下十年";
      modeBtn.classList.add("in-year-mode");
      modeBtn.title = "点击返回月份选择";

      for (let y = start - 1; y <= start + 10; y++) {
        const b = document.createElement("button");
        b.type = "button";
        const outRange = y < 1901 || y > 2100;
        const isEdge = y < start || y > start + 9;
        b.className = "ym-month-btn";
        if (isEdge) b.classList.add("is-out");
        if (y === state.pickerYear) b.classList.add("active");
        else if (y === curY) b.classList.add("is-current");
        b.disabled = outRange;
        b.innerHTML = y === curY
          ? `<span>${y}</span><span class="ym-sub-tag">今年</span>`
          : `<span>${y}</span>`;
        b.addEventListener("click", (e) => {
          e.stopPropagation();
          state.pickerYear = y;
          state.pickerMode = "month";
          renderYMPopover();
        });
        box.appendChild(b);
      }
      return;
    }

    $("ymYearLabel").textContent = `${state.pickerYear}年`;
    $("ymPrevYear").title = "上一年";
    $("ymNextYear").title = "下一年";
    modeBtn.classList.remove("in-year-mode");
    modeBtn.title = "点击切换选择年份";

    for (let m = 1; m <= 12; m++) {
      const b = document.createElement("button");
      b.type = "button";
      const isActive = state.pickerYear === state.viewYear && m === state.viewMonth;
      const isCur = state.pickerYear === curY && m === curM;
      b.className = "ym-month-btn";
      if (isActive) b.classList.add("active");
      else if (isCur) b.classList.add("is-current");
      b.innerHTML = isCur
        ? `<span>${m}月</span><span class="ym-sub-tag">本月</span>`
        : `<span>${m}月</span>`;
      b.addEventListener("click", async () => {
        closeYMPopover();
        await loadMonth(state.pickerYear, m, true);
      });
      box.appendChild(b);
    }
  }

  async function saveSettingsPatch(patch) {
    const next = { ...state.settings, ...patch };
    const saved = await api("/api/settings", { method: "PUT", body: JSON.stringify(next) });
    state.settings = saved;
    renderSettingsControls();
    return saved;
  }

  async function refreshBootstrap() {
    const data = await api("/api/bootstrap");
    state.today = data.today;
    state.settings = data.settings;
    if (data.systemTheme) state.systemTheme = data.systemTheme;
    if (data.clockFormat) {
      state.clockFormat = data.clockFormat;
      if (state.appliedTaskbarSeconds === null) {
        state.appliedTaskbarSeconds = !!data.clockFormat.showSeconds;
      }
    }
    state.workToday = data.workToday || null;
    state.countdown = data.countdown || null;
    state.upcomingHolidays = data.upcomingHolidays || [];
    state.countdowns = data.countdowns || [];
    state.subscriptions = data.subscriptions || [];
    state.weather = data.weather || null;
    state.timeSync = data.timeSync || null;
    state.update = data.update || null;
    state.version = data.version || "1.7.0";
    $("appVersion").textContent = `v${state.version}`;
    renderSettingsControls();
    renderSubscriptions();
    renderWeather();
    renderCountdownCard();
    renderTimeSyncStatus();
    renderUpdateState();
  }

  function formatBytes(n) {
    const v = Number(n) || 0;
    if (v <= 0) return "0 B";
    if (v < 1024) return `${v} B`;
    if (v < 1024 * 1024) return `${(v / 1024).toFixed(0)} KB`;
    return `${(v / (1024 * 1024)).toFixed(2)} MB`;
  }

  function isUpdateBusy(st) {
    return !!st && (st.state === "downloading" || st.state === "verifying" || st.state === "restarting");
  }

  function startUpdatePolling() {
    if (state.updatePollTimer !== null) return;
    state.updatePollTimer = setInterval(async () => {
      try {
        const st = await api("/api/update/status");
        if (st) {
          state.update = st;
          renderUpdateState();
          if (!isUpdateBusy(st)) stopUpdatePolling();
        }
      } catch { /* ignore transient poll errors */ }
    }, 350);
  }

  function stopUpdatePolling() {
    if (state.updatePollTimer !== null) {
      clearInterval(state.updatePollTimer);
      state.updatePollTimer = null;
    }
  }

  function openUpdateModal() {
    renderUpdateState();
    $("updateModalBackdrop").classList.remove("hidden");
  }

  function closeUpdateModal() {
    const el = $("updateModalBackdrop");
    if (el) el.classList.add("hidden");
  }

  function formatReleaseNotes(raw) {
    if (!raw) return "";
    const out = [];
    let prevBlank = true;
    for (const rawLine of String(raw).split(/\r?\n/)) {
      let line = rawLine.trim();
      if (/^\*{0,2}Full Changelog\*{0,2}\s*:/i.test(line)) continue;
      if (/^#{1,6}\s*What's Changed\s*$/i.test(line)) continue;
      if (!line) {
        if (!prevBlank) {
          out.push("");
          prevBlank = true;
        }
        continue;
      }
      line = line
        .replace(/^#{1,6}\s+/, "")
        .replace(/^[-*]\s+/, "• ")
        .replaceAll("**", "")
        .replaceAll("`", "");
      out.push(line);
      prevBlank = false;
    }
    while (out.length > 0 && out[out.length - 1] === "") out.pop();
    return out.join("\n").trim();
  }

  function renderUpdateState() {
    const st = state.update;
    const dot = $("settingsUpdateDot");
    const btn = $("checkUpdateBtn");
    const modalOpen = !$("updateModalBackdrop").classList.contains("hidden");
    const hasUpdate = !!(st && st.hasUpdate);
    const isReady = !!(st && st.state === "ready");
    const busy = isUpdateBusy(st);

    if (dot) dot.classList.toggle("hidden", !hasUpdate && !busy && !isReady);
    if (btn) {
      btn.classList.toggle("has-update", hasUpdate || busy || isReady);
      if (st && st.state === "checking") {
        btn.textContent = "检查中...";
        btn.disabled = true;
      } else if (st && st.state === "downloading") {
        btn.textContent = `下载 ${st.progress || 0}%`;
        btn.disabled = false;
      } else if (st && st.state === "verifying") {
        btn.textContent = "校验中...";
        btn.disabled = false;
      } else if (st && st.state === "restarting") {
        btn.textContent = "重启中...";
        btn.disabled = true;
      } else if (isReady) {
        btn.textContent = "已就绪 · 重启";
        btn.disabled = false;
      } else if (hasUpdate) {
        btn.textContent = `新版本 v${st.latestVersion}`;
        btn.disabled = false;
      } else {
        btn.textContent = "检查更新";
        btn.disabled = false;
      }
    }

    if (!st) return;

    const verLabel = st.latestVersion ? `v${st.latestVersion}` : `v${state.version}`;
    $("updVerTag").textContent = verLabel;

    let title = "软件更新";
    if (st.state === "downloading") title = "正在下载更新";
    else if (st.state === "verifying") title = "正在校验安装包";
    else if (st.state === "restarting") title = "更新完成，正在重启";
    else if (isReady) title = "新版本已准备就绪";
    else if (hasUpdate) title = "发现新版本";
    else if (st.state === "error") title = "更新异常";
    $("updModalTitle").textContent = title;

    const metaParts = [`当前 v${st.currentVersion || state.version}`];
    if (st.assetSize > 0) metaParts.push(formatBytes(st.assetSize));
    if (st.publishedAt) metaParts.push(st.publishedAt.slice(0, 10));
    $("updMeta").textContent = metaParts.join(" · ");

    const notesEl = $("updNotes");
    const cleanedNotes = formatReleaseNotes(st.releaseNotes);
    notesEl.textContent = cleanedNotes || (isReady
      ? "更新包已下载并校验完成，点击「立即重启更新」或收起日历后将自动完成升级。"
      : "包含界面体验优化与问题修复，点击「立即更新」即可一键升级。");

    const progBox = $("updProgressBox");
    const progFill = $("updProgressFill");
    const progText = $("updProgressText");
    if (busy) {
      progBox.classList.remove("hidden");
      const pct = Math.max(0, Math.min(100, Number(st.progress) || 0));
      progFill.style.width = `${pct}%`;
      if (st.state === "downloading") {
        progText.textContent = st.totalBytes > 0
          ? `已下载 ${formatBytes(st.downloadedBytes)} / ${formatBytes(st.totalBytes)} (${pct}%)`
          : `已下载 ${formatBytes(st.downloadedBytes)}`;
      } else if (st.state === "verifying") {
        progText.textContent = "正在验证文件完整性...";
      } else {
        progText.textContent = "即将自动重启至新版本...";
      }
      if (!document.hidden && modalOpen) startUpdatePolling();
    } else {
      progBox.classList.add("hidden");
      stopUpdatePolling();
    }

    const errBox = $("updErrorBox");
    if (st.state === "error" && st.error) {
      errBox.classList.remove("hidden");
      $("updErrorText").textContent = st.error;
    } else {
      errBox.classList.add("hidden");
    }

    const applyBtn = $("updApplyBtn");
    const openBtn = $("updOpenReleaseBtn");
    $("updCloseBtn").disabled = st.state === "restarting";
    openBtn.disabled = st.state === "restarting";

    if (busy) {
      applyBtn.disabled = true;
      applyBtn.textContent = st.state === "verifying" ? "校验中..." : st.state === "restarting" ? "重启中..." : "下载中...";
      applyBtn.classList.remove("hidden");
    } else if (isReady) {
      applyBtn.disabled = false;
      applyBtn.textContent = "立即重启更新";
      applyBtn.classList.remove("hidden");
    } else if (hasUpdate && st.downloadUrl && st.canSelfUpdate !== false) {
      applyBtn.disabled = false;
      applyBtn.textContent = st.state === "error" ? "重试更新" : "立即更新";
      applyBtn.classList.remove("hidden");
    } else {
      applyBtn.classList.add("hidden");
    }
  }

  async function switchWeatherCity(opt) {
    try {
      const res = await api("/api/weather/city", { method: "PUT", body: JSON.stringify(opt) });
      state.weather = res.weather;
      state.settings = res.settings;
      setWeatherCityPickerOpen(false);
      renderWeather();
      showToast(`已切换城市：${opt.name || opt.city}`);
    } catch (e) { showToast(e.message, true); }
  }

  async function searchWeatherCities() {
    const q = $("wpSearchInput").value.trim();
    if (!q) return;
    const btn = $("wpSearchBtn");
    btn.disabled = true;
    try {
      const list = await api(`/api/weather/search?q=${encodeURIComponent(q)}`);
      const box = $("wpResults");
      box.innerHTML = "";
      if (!list || list.length === 0) {
        box.innerHTML = `<div class="wp-desc" style="padding:4px 6px;">未找到相关城市</div>`;
      } else {
        for (const item of list) {
          const b = document.createElement("button");
          b.type = "button";
          b.className = "wp-result-btn";
          const sub = [item.admin1, item.country !== "中国" ? item.country : ""].filter(Boolean).join(" · ");
          b.textContent = sub ? `${item.name}（${sub}）` : item.name;
          b.addEventListener("click", () => switchWeatherCity(item));
          box.appendChild(b);
        }
      }
      box.classList.remove("hidden");
    } catch (e) { showToast(e.message, true); }
    finally { btn.disabled = false; }
  }

  function normalizeTodoTime(raw) {
    const s = String(raw || "").trim().replaceAll("：", ":").replaceAll(".", ":").replace(/\s+/g, ":");
    if (!s) return "";
    let hh = -1;
    let mm = -1;
    let m = /^(\d{1,2}):(\d{1,2})$/.exec(s);
    if (m) {
      hh = Number(m[1]);
      mm = Number(m[2]);
    } else if (/^\d{1,2}$/.test(s)) {
      hh = Number(s);
      mm = 0;
    } else if (/^\d{3}$/.test(s)) {
      hh = Number(s.slice(0, 1));
      mm = Number(s.slice(1));
    } else if (/^\d{4}$/.test(s)) {
      hh = Number(s.slice(0, 2));
      mm = Number(s.slice(2));
    } else {
      return null;
    }
    if (!Number.isInteger(hh) || !Number.isInteger(mm) || hh < 0 || hh > 23 || mm < 0 || mm > 59) return null;
    return `${String(hh).padStart(2, "0")}:${String(mm).padStart(2, "0")}`;
  }

  function getTtpRefs(target) {
    if (target === "detail") {
      return {
        form: $("ddTodoForm"),
        input: $("ddTodoInput"),
        timeInput: $("ddTodoTime"),
        toggle: $("ddTodoTimeToggle"),
      };
    }
    return {
      form: $("todoForm"),
      input: $("todoInput"),
      timeInput: $("todoTime"),
      toggle: $("todoTimeToggle"),
    };
  }

  function defaultNextHalfHour() {
    const now = new Date();
    const total = (Math.floor((now.getHours() * 60 + now.getMinutes() + 30) / 30) * 30) % 1440;
    return { h: Math.floor(total / 60), m: total % 60 };
  }

  function highlightTodoTimePicker() {
    const hm = formatHM(state.ttpHour, state.ttpMin);
    $("ttpPreview").textContent = hm;
    document.querySelectorAll("#ttpHours .tp-opt").forEach((b) => {
      b.classList.toggle("active", Number(b.dataset.val) === state.ttpHour);
    });
    document.querySelectorAll("#ttpMins .tp-opt").forEach((b) => {
      b.classList.toggle("active", Number(b.dataset.val) === state.ttpMin);
    });
    document.querySelectorAll("#ttpPresets .ttp-preset").forEach((b) => {
      b.classList.toggle("active", b.dataset.time === hm);
    });
  }

  function applyTodoTimeSelection(h, m, closeAfter = false) {
    const target = state.ttpTarget;
    state.ttpHour = h;
    state.ttpMin = m;
    const hm = formatHM(h, m);
    if (target) {
      const refs = getTtpRefs(target);
      refs.timeInput.value = hm;
      refs.timeInput.classList.remove("hidden");
      refs.toggle.classList.add("active");
    }
    highlightTodoTimePicker();
    if (closeAfter && target) {
      const refs = getTtpRefs(target);
      closeTodoTimePicker();
      refs.input.focus();
    }
  }

  function buildTodoTimePickerLists() {
    const hBox = $("ttpHours");
    if (hBox.children.length === 0) {
      for (let h = 0; h < 24; h++) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "tp-opt";
        b.dataset.val = String(h);
        b.textContent = String(h).padStart(2, "0");
        b.addEventListener("click", () => applyTodoTimeSelection(h, state.ttpMin, false));
        hBox.appendChild(b);
      }
    }
    const mBox = $("ttpMins");
    if (mBox.children.length === 0) {
      for (let m = 0; m < 60; m += 5) {
        const b = document.createElement("button");
        b.type = "button";
        b.className = "tp-opt";
        b.dataset.val = String(m);
        b.textContent = String(m).padStart(2, "0");
        b.addEventListener("click", () => applyTodoTimeSelection(state.ttpHour, m, false));
        mBox.appendChild(b);
      }
    }
  }

  function positionTodoTimePicker(target) {
    const picker = $("todoTimePicker");
    const refs = getTtpRefs(target);
    const formRect = refs.form.getBoundingClientRect();
    const appRect = $("app").getBoundingClientRect();
    const pW = picker.offsetWidth || 238;
    const pH = picker.offsetHeight || 220;
    let left = formRect.right - appRect.left - pW;
    left = Math.max(10, Math.min(appRect.width - pW - 10, left));
    let top = formRect.bottom - appRect.top + 6;
    if (top + pH > appRect.height - 10) {
      top = Math.max(10, formRect.top - appRect.top - pH - 6);
    }
    picker.style.left = `${Math.round(left)}px`;
    picker.style.top = `${Math.round(top)}px`;
  }

  function openTodoTimePicker(target) {
    const picker = $("todoTimePicker");
    if (state.ttpTarget === target && !picker.classList.contains("hidden")) {
      closeTodoTimePicker();
      return;
    }
    buildTodoTimePickerLists();
    state.ttpTarget = target;
    const refs = getTtpRefs(target);
    const parsed = normalizeTodoTime(refs.timeInput.value);
    if (parsed) {
      const [h, m] = parsed.split(":").map(Number);
      state.ttpHour = h;
      state.ttpMin = m;
    } else {
      const def = defaultNextHalfHour();
      state.ttpHour = def.h;
      state.ttpMin = def.m;
    }
    refs.timeInput.classList.remove("hidden");
    refs.toggle.classList.add("active");
    highlightTodoTimePicker();
    picker.classList.remove("hidden");
    positionTodoTimePicker(target);
    requestAnimationFrame(() => {
      scrollOptionToCenter($("ttpHours"), ".tp-opt.active");
      scrollOptionToCenter($("ttpMins"), ".tp-opt.active");
    });
  }

  function closeTodoTimePicker() {
    const picker = $("todoTimePicker");
    if (picker) picker.classList.add("hidden");
    if (state.ttpTarget) {
      const refs = getTtpRefs(state.ttpTarget);
      if (!refs.timeInput.value.trim()) {
        refs.timeInput.classList.add("hidden");
        refs.toggle.classList.remove("active");
      }
    }
    state.ttpTarget = null;
  }

  function clearTodoTime(target) {
    if (!target) { closeTodoTimePicker(); return; }
    const refs = getTtpRefs(target);
    refs.timeInput.value = "";
    refs.timeInput.classList.add("hidden");
    refs.toggle.classList.remove("active");
    state.ttpTarget = null;
    $("todoTimePicker").classList.add("hidden");
    refs.input.focus();
  }

  async function createTodoForSelectedDate(rawText, rawTime) {
    const text = rawText.trim();
    if (!text) return false;
    const normTime = normalizeTodoTime(rawTime);
    if (normTime === null) { showToast("请输入有效时间，如 09:30 或 1430", true); return false; }
    try {
      await api("/api/todos", {
        method: "POST",
        body: JSON.stringify({ date: state.selectedDate || localDateStr(), text, time: normTime }),
      });
      await loadMonth(state.viewYear, state.viewMonth);
      showToast("已添加待办");
      return true;
    } catch (err) {
      showToast(err.message, true);
      return false;
    }
  }

  async function submitTodo() {
    const ok = await createTodoForSelectedDate($("todoInput").value, $("todoTime").value);
    if (ok) {
      closeTodoTimePicker();
      $("todoInput").value = "";
      $("todoTime").value = "";
      setTimeInputVisible(false);
    }
  }

  async function submitDayDetailTodo() {
    const ok = await createTodoForSelectedDate($("ddTodoInput").value, $("ddTodoTime").value);
    if (ok) {
      closeTodoTimePicker();
      $("ddTodoInput").value = "";
      $("ddTodoTime").value = "";
      setDdTimeInputVisible(false);
    }
  }

  async function jumpToToday() {
    closeTodoTimePicker();
    const todayStr = localDateStr();
    const now = new Date();
    state.selectedDate = todayStr;
    await loadMonth(now.getFullYear(), now.getMonth() + 1, true);
  }

  function setTimeInputVisible(show) {
    $("todoTime").classList.toggle("hidden", !show);
    $("todoTimeToggle").classList.toggle("active", show);
    if (show) $("todoTime").focus();
  }

  // --- Day Right-Click Context Menu & Quick Countdown Modal ---

  function closeDayContextMenu() {
    $("dayContextMenu").classList.add("hidden");
    document.querySelectorAll(".day-cell.is-ctx-target").forEach((el) => el.classList.remove("is-ctx-target"));
    state.ctxDay = null;
  }

  function openDayContextMenu(e, dayObj, cellEl) {
    closeDayContextMenu();
    closeAllPopovers();
    closeYMPopover();
    closeTimePicker();

    state.ctxDay = dayObj;
    if (cellEl) cellEl.classList.add("is-ctx-target");

    const wk = WEEKDAYS_CN[dayObj.weekday] || "";
    const tag = (dayObj.festivals && dayObj.festivals[0]) || dayObj.jieQi || (dayObj.holiday ? dayObj.holiday.name : `${dayObj.lunarMonth}${dayObj.lunarDay}`);
    $("ctxHeader").textContent = `${dayObj.month}月${dayObj.day}日 ${wk} · ${tag}`;
    $("ctxTodayDiv").classList.toggle("hidden", !!dayObj.isToday);
    $("ctxTodayBtn").classList.toggle("hidden", !!dayObj.isToday);

    const menu = $("dayContextMenu");
    menu.classList.remove("hidden");
    const appRect = $("app").getBoundingClientRect();
    const mW = menu.offsetWidth || 168;
    const mH = menu.offsetHeight || 152;
    let x = e.clientX - appRect.left;
    let y = e.clientY - appRect.top;
    if (x + mW > appRect.width - 8) x = appRect.width - mW - 8;
    if (y + mH > appRect.height - 8) y = appRect.height - mH - 8;
    menu.style.left = `${Math.max(8, x)}px`;
    menu.style.top = `${Math.max(8, y)}px`;
  }

  function renderQcdSwatches() {
    const box = $("qcdSwatches");
    box.innerHTML = "";
    for (const c of SWATCH_COLORS) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = `swatch ${state.qcdColor === c ? "active" : ""}`;
      b.style.background = c;
      b.addEventListener("click", () => { state.qcdColor = c; renderQcdSwatches(); });
      box.appendChild(b);
    }
  }

  function openQuickCountdownModal(dayObj) {
    state.qcdDate = dayObj.date;
    state.qcdColor = SWATCH_COLORS[(state.countdowns.length) % SWATCH_COLORS.length];
    const now = new Date();
    const todayZero = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const targetZero = parseDateStr(dayObj.date);
    const diff = Math.round((targetZero - todayZero) / 86400000);
    const diffText = diff === 0 ? "就是今天" : diff > 0 ? `还有 ${diff} 天` : `已过 ${-diff} 天`;
    $("qcdDateTag").textContent = `${dayObj.month}月${dayObj.day}日 · ${diffText}`;

    const suggested = (dayObj.festivals && dayObj.festivals[0])
      || (dayObj.holiday ? dayObj.holiday.name : "")
      || dayObj.jieQi
      || "";
    $("qcdNameInput").value = suggested;
    $("qcdPinnedInput").checked = (state.countdowns.length === 0);
    $("qcdYearlyInput").checked = false;
    renderQcdSwatches();

    $("quickCdBackdrop").classList.remove("hidden");
    setTimeout(() => {
      const inp = $("qcdNameInput");
      inp.focus();
      inp.select();
    }, 30);
  }

  function closeQuickCountdownModal() {
    $("quickCdBackdrop").classList.add("hidden");
    state.qcdDate = "";
  }

  async function copyDaySummary(d) {
    const wk = WEEKDAYS_CN[d.weekday] || "";
    const parts = [`${d.year}年${d.month}月${d.day}日 ${wk}`, `${d.ganZhiYear}${d.shengXiao}年 ${d.lunarMonth}${d.lunarDay}`];
    if (d.jieQi) parts.push(d.jieQi);
    else if (d.festivals && d.festivals.length > 0) parts.push(d.festivals[0]);
    if (d.holiday) parts.push(`${d.holiday.name}(${d.holiday.isOffDay ? "休" : "班"})`);
    const text = parts.join(" · ");
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      document.execCommand("copy");
      ta.remove();
    }
    showToast("已复制日期信息");
  }

  function bindEvents() {
    $("todayJumpHeader").addEventListener("click", jumpToToday);
    const festCharmEl = $("festCharm");
    if (festCharmEl) {
      festCharmEl.addEventListener("click", (e) => {
        e.stopPropagation();
        if (state.activeFestival) triggerFestivalFx(state.activeFestival);
      });
      festCharmEl.addEventListener("contextmenu", (e) => {
        e.preventDefault();
        e.stopPropagation();
        if (state.today) {
          state.dismissedFestDate = state.today.date;
          renderFestivalEasterEgg();
          clearFestivalFx();
          showToast("已隐藏今日节日彩蛋");
        }
      });
    }
    $("todaySub").addEventListener("click", async (e) => {
      e.stopPropagation();
      await jumpToToday();
      openAlmanacPopover();
    });
    $("backTodayBtn").addEventListener("click", jumpToToday);
    $("prevMonthBtn").addEventListener("click", () => { closeYMPopover(); closeTodoTimePicker(); closeDayDetailPopover(); closeAlmanacPopover(); loadMonth(state.viewYear, state.viewMonth - 1, true); });
    $("nextMonthBtn").addEventListener("click", () => { closeYMPopover(); closeTodoTimePicker(); closeDayDetailPopover(); closeAlmanacPopover(); loadMonth(state.viewYear, state.viewMonth + 1, true); });

    $("agendaToggleBtn").addEventListener("click", () => { closeTodoTimePicker(); closeDayDetailPopover(); closeAlmanacPopover(); setAgendaExpanded(!state.settings.agendaExpanded, false); });
    $("agendaBarLeft").addEventListener("click", () => { closeTodoTimePicker(); closeDayDetailPopover(); closeAlmanacPopover(); setAgendaExpanded(!state.settings.agendaExpanded, false); });
    $("agendaQuickAddBtn").addEventListener("click", (e) => { e.stopPropagation(); closeTodoTimePicker(); closeDayDetailPopover(); closeAlmanacPopover(); setAgendaExpanded(true, true); });
    $("clearDoneBtn").addEventListener("click", clearCompletedTodos);

    // Floating todo time picker interactions
    $("todoTimePicker").addEventListener("click", (e) => e.stopPropagation());
    $("ttpDoneBtn").addEventListener("click", () => applyTodoTimeSelection(state.ttpHour, state.ttpMin, true));
    $("ttpClearBtn").addEventListener("click", () => clearTodoTime(state.ttpTarget));
    document.querySelectorAll("#ttpPresets .ttp-preset").forEach((btn) => {
      btn.addEventListener("click", () => {
        const [h, m] = (btn.dataset.time || "09:00").split(":").map(Number);
        applyTodoTimeSelection(h, m, true);
      });
    });

    // Frosted backdrop click dismisses floating popovers without clicking through
    $("popoverBackdrop").addEventListener("click", (e) => {
      e.stopPropagation();
      closeAllPopovers();
    });

    // Day detail popover interactions (stop propagation so inline DOM updates never trigger outside-click dismiss)
    $("dayDetailPopover").addEventListener("click", (e) => {
      e.stopPropagation();
      if (!$("todoTimePicker").classList.contains("hidden") && !$("ddTodoForm").contains(e.target)) {
        closeTodoTimePicker();
      }
    });
    $("weatherPopover").addEventListener("click", (e) => e.stopPropagation());
    $("countdownPopover").addEventListener("click", (e) => e.stopPropagation());
    $("wpCloseBtn").addEventListener("click", closeAllPopovers);
    $("cpCloseBtn").addEventListener("click", closeAllPopovers);
    $("qcdCloseBtn").addEventListener("click", closeQuickCountdownModal);
    $("cpHolFoldBtn").addEventListener("click", () => {
      state.holidaysCollapsed = !state.holidaysCollapsed;
      renderCountdownPopover();
    });
    $("cpHolMoreBtn").addEventListener("click", () => {
      state.holidaysShowAll = !state.holidaysShowAll;
      renderCountdownPopover();
    });
    $("ddCloseBtn").addEventListener("click", closeDayDetailPopover);
    $("ddPrevBtn").addEventListener("click", () => stepPopupDay(-1));
    $("ddNextBtn").addEventListener("click", () => stepPopupDay(1));
    $("ddTodayBtn").addEventListener("click", jumpToToday);
    $("ddAlmanacBtn").addEventListener("click", (e) => {
      e.stopPropagation();
      openAlmanacPopover();
    });
    $("almanacPopover").addEventListener("click", (e) => e.stopPropagation());
    $("almDetailBtn").addEventListener("click", (e) => {
      e.stopPropagation();
      openDayDetailPopover();
    });
    $("almCloseBtn").addEventListener("click", closeAlmanacPopover);
    $("almPrevBtn").addEventListener("click", () => stepPopupDay(-1));
    $("almNextBtn").addEventListener("click", () => stepPopupDay(1));
    $("almTodayBtn").addEventListener("click", jumpToToday);
    $("ddClearDoneBtn").addEventListener("click", clearCompletedTodos);
    $("ddTodoTimeToggle").addEventListener("click", (e) => {
      e.stopPropagation();
      openTodoTimePicker("detail");
    });
    $("ddTodoTime").addEventListener("click", (e) => {
      e.stopPropagation();
      if (state.ttpTarget !== "detail") openTodoTimePicker("detail");
    });
    $("ddTodoTime").addEventListener("input", () => {
      const parsed = normalizeTodoTime($("ddTodoTime").value);
      if (parsed && state.ttpTarget === "detail") {
        const [h, m] = parsed.split(":").map(Number);
        state.ttpHour = h;
        state.ttpMin = m;
        highlightTodoTimePicker();
      }
    });
    $("ddTodoTime").addEventListener("blur", () => {
      const raw = $("ddTodoTime").value.trim();
      const parsed = normalizeTodoTime(raw);
      if (raw && parsed) $("ddTodoTime").value = parsed;
    });
    $("ddTodoForm").addEventListener("submit", (e) => { e.preventDefault(); submitDayDetailTodo(); });
    const onDdTodoKeyDown = (e) => { if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); submitDayDetailTodo(); } };
    $("ddTodoInput").addEventListener("keydown", onDdTodoKeyDown);
    $("ddTodoTime").addEventListener("keydown", onDdTodoKeyDown);

    // Popovers mutual exclusion
    $("monthPickerBtn").addEventListener("click", (e) => {
      e.stopPropagation();
      closeAllPopovers();
      const pop = $("ymPopover");
      if (pop.classList.contains("hidden")) {
        state.pickerYear = state.viewYear;
        state.pickerMode = "month";
        state.pickerDecadeStart = Math.floor(state.viewYear / 10) * 10;
        renderYMPopover();
        pop.classList.remove("hidden");
        $("monthPickerBtn").classList.add("open");
      } else {
        closeYMPopover();
      }
    });
    $("ymModeBtn").addEventListener("click", (e) => {
      e.stopPropagation();
      if (state.pickerMode === "month") {
        state.pickerDecadeStart = Math.floor(state.pickerYear / 10) * 10;
        state.pickerMode = "year";
      } else {
        state.pickerMode = "month";
      }
      renderYMPopover();
    });
    $("ymPrevYear").addEventListener("click", (e) => {
      e.stopPropagation();
      if (state.pickerMode === "year") state.pickerDecadeStart = Math.max(1900, state.pickerDecadeStart - 10);
      else state.pickerYear = Math.max(1901, state.pickerYear - 1);
      renderYMPopover();
    });
    $("ymNextYear").addEventListener("click", (e) => {
      e.stopPropagation();
      if (state.pickerMode === "year") state.pickerDecadeStart = Math.min(2100, state.pickerDecadeStart + 10);
      else state.pickerYear = Math.min(2100, state.pickerYear + 1);
      renderYMPopover();
    });
    $("ymPopover").addEventListener("wheel", (e) => {
      e.preventDefault();
      e.stopPropagation();
      if (state.wheelLock || Math.abs(e.deltaY) < 8) return;
      state.wheelLock = true;
      const step = e.deltaY > 0 ? 1 : -1;
      if (state.pickerMode === "year") {
        state.pickerDecadeStart = Math.max(1900, Math.min(2100, state.pickerDecadeStart + step * 10));
      } else {
        state.pickerYear = Math.max(1901, Math.min(2100, state.pickerYear + step));
      }
      renderYMPopover();
      setTimeout(() => { state.wheelLock = false; }, 140);
    }, { passive: false });

    $("weatherPill").addEventListener("click", (e) => {
      e.stopPropagation();
      closeYMPopover();
      closeTodoTimePicker();
      closeTimePicker();
      closeDayDetailPopover();
      closeAlmanacPopover();
      $("countdownPopover").classList.add("hidden");
      $("workPopover").classList.add("hidden");
      const willOpen = $("weatherPopover").classList.contains("hidden");
      if (!willOpen) setWeatherCityPickerOpen(false);
      else {
        renderWeatherTimestamp();
        const pillRect = $("weatherPill").getBoundingClientRect();
        const appRect = $("app").getBoundingClientRect();
        const topPx = Math.round(pillRect.bottom - appRect.top + 6);
        const wp = $("weatherPopover");
        wp.style.top = `${topPx}px`;
        wp.style.maxHeight = `${Math.max(240, Math.round(appRect.height - topPx - 14))}px`;
      }
      $("weatherPopover").classList.toggle("hidden", !willOpen);
      syncPopoverBackdrop();
    });
    $("wpCityBtn").addEventListener("click", (e) => {
      e.stopPropagation();
      setWeatherCityPickerOpen($("wpCityPicker").classList.contains("hidden"));
    });
    $("wpRefreshBtn").addEventListener("click", async () => {
      try { state.weather = await api("/api/weather/refresh", { method: "POST" }); renderWeather(); showToast("天气已更新"); }
      catch (e) { showToast(e.message, true); }
    });
    $("wpSearchBtn").addEventListener("click", searchWeatherCities);
    $("wpSearchInput").addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); searchWeatherCities(); }
    });

    $("calCountdownPill").addEventListener("click", (e) => {
      e.stopPropagation();
      closeYMPopover();
      closeTodoTimePicker();
      closeTimePicker();
      closeDayDetailPopover();
      closeAlmanacPopover();
      $("weatherPopover").classList.add("hidden");
      $("workPopover").classList.add("hidden");
      closeDayContextMenu();
      const pop = $("countdownPopover");
      if (pop.classList.contains("hidden")) {
        renderCountdownPopover();
        const pillRect = $("calCountdownPill").getBoundingClientRect();
        const appRect = $("app").getBoundingClientRect();
        const topPx = Math.round(pillRect.bottom - appRect.top + 6);
        pop.style.top = `${topPx}px`;
        pop.style.maxHeight = `${Math.max(240, Math.round(appRect.height - topPx - 14))}px`;
        pop.classList.remove("hidden");
      } else {
        closeDatePicker();
        pop.classList.add("hidden");
      }
      syncPopoverBackdrop();
    });

    $("countdownCard").addEventListener("click", (e) => {
      e.stopPropagation();
      if ($("workPopover").classList.contains("hidden")) {
        openWorkPopover();
      } else {
        closeWorkPopover();
      }
    });
    $("workPopover").addEventListener("click", (e) => {
      e.stopPropagation();
      const tp = $("wkTimePicker");
      if (!tp.classList.contains("hidden") && !tp.contains(e.target) && !$("wkStartBtn").contains(e.target) && !$("wkEndBtn").contains(e.target)) {
        closeTimePicker();
      }
    });
    $("wpkCloseBtn").addEventListener("click", closeWorkPopover);

    // Work schedule controls (in #workPopover and #workSettingsGroup summary row)
    const openWorkFromSettings = () => {
      if (state.settings.workEnabled === false) return;
      openWorkPopover(true);
    };
    $("wkSummaryRow").addEventListener("click", (e) => {
      if (e.target === $("wkEnabled") || $("wkOpenBtn").contains(e.target)) return;
      e.stopPropagation();
      openWorkFromSettings();
    });
    $("wkOpenBtn").addEventListener("click", (e) => {
      e.stopPropagation();
      openWorkFromSettings();
    });
    $("wkEnabled").addEventListener("click", (e) => e.stopPropagation());
    $("wkEnabled").addEventListener("change", (e) => {
      if (!e.target.checked) closeWorkPopover();
      updateWorkSettings({ workEnabled: e.target.checked });
    });
    $("wkStartBtn").addEventListener("click", (e) => { e.stopPropagation(); openTimePicker("start"); });
    $("wkEndBtn").addEventListener("click", (e) => { e.stopPropagation(); openTimePicker("end"); });
    $("tpDoneBtn").addEventListener("click", closeTimePicker);
    document.querySelectorAll("#tpQuickMins .tp-qmin").forEach((b) => {
      b.addEventListener("click", () => applyTimeSelection(state.tpHour, Number(b.dataset.min)));
    });
    $("wkRespectHol").addEventListener("change", (e) => updateWorkSettings({ workRespectHolidays: e.target.checked }));

    document.querySelectorAll("#wkPresets .wk-preset-chip").forEach((b) => {
      b.addEventListener("click", () => {
        closeTimePicker();
        updateWorkSettings({ workStart: b.dataset.start, workEnd: b.dataset.end });
      });
    });
    document.querySelectorAll("#wkRestModeSeg .seg-btn").forEach((b) => {
      b.addEventListener("click", () => updateWorkSettings({ workRestMode: b.dataset.mode }));
    });
    document.querySelectorAll("#wkAltCurrentSeg .seg-btn").forEach((b) => {
      b.addEventListener("click", () => {
        const wantBig = b.dataset.big === "1";
        const anchor = mondayOf(new Date());
        if (!wantBig) anchor.setDate(anchor.getDate() - 7);
        updateWorkSettings({ workAltBigWeekAnchor: localDateStr(anchor) });
      });
    });

    // Custom mini date picker for countdown add form
    $("cdDateBtn").addEventListener("click", (e) => { e.stopPropagation(); openDatePicker(); });
    $("dpPrevMonth").addEventListener("click", () => {
      state.dpMonth--;
      if (state.dpMonth < 1) { state.dpMonth = 12; state.dpYear--; }
      renderDatePicker();
    });
    $("dpNextMonth").addEventListener("click", () => {
      state.dpMonth++;
      if (state.dpMonth > 12) { state.dpMonth = 1; state.dpYear++; }
      renderDatePicker();
    });
    $("dpTodayBtn").addEventListener("click", () => {
      state.cdDraftDate = localDateStr();
      updateCdDateButton();
      closeDatePicker();
    });

    $("countdownAddForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const name = $("cdNameInput").value.trim();
      const date = state.cdDraftDate;
      const yearly = $("cdYearlyInput").checked;
      if (!name) { $("cdNameInput").focus(); return; }
      if (!date) {
        if ($("cdDatePicker").classList.contains("hidden")) openDatePicker();
        showToast("请先选择日期", true);
        return;
      }
      try {
        const color = SWATCH_COLORS[(state.countdowns.length) % SWATCH_COLORS.length];
        state.countdowns = await api("/api/countdowns", {
          method: "POST",
          body: JSON.stringify({ name, date, yearly, color, pinned: state.countdowns.length === 0 }),
        });
        $("cdNameInput").value = "";
        state.cdDraftDate = "";
        $("cdYearlyInput").checked = false;
        closeDatePicker();
        updateCdDateButton();
        renderCountdownPopover();
        renderCountdownCard();
        showToast("已添加倒数日");
      } catch (err) { showToast(err.message, true); }
    });

    // Day right-click context menu actions
    $("dayContextMenu").addEventListener("click", (e) => e.stopPropagation());
    document.querySelectorAll("#dayContextMenu .ctx-item").forEach((btn) => {
      btn.addEventListener("click", async (e) => {
        e.stopPropagation();
        const d = state.ctxDay;
        const action = btn.dataset.ctx;
        closeDayContextMenu();
        if (!d) return;
        if (action === "countdown") {
          openQuickCountdownModal(d);
        } else if (action === "todo") {
          await selectDate(d.date, !d.inMonth);
          await setAgendaExpanded(true, true);
        } else if (action === "almanac") {
          await selectDate(d.date, !d.inMonth);
          openAlmanacPopover();
        } else if (action === "copy") {
          await copyDaySummary(d);
        } else if (action === "today") {
          await jumpToToday();
        }
      });
    });

    $("qcdCancelBtn").addEventListener("click", closeQuickCountdownModal);
    $("quickCdBackdrop").addEventListener("click", (e) => {
      if (e.target === $("quickCdBackdrop")) closeQuickCountdownModal();
    });
    $("quickCdForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const name = $("qcdNameInput").value.trim();
      const date = state.qcdDate;
      if (!name || !date) return;
      try {
        state.countdowns = await api("/api/countdowns", {
          method: "POST",
          body: JSON.stringify({
            name,
            date,
            yearly: $("qcdYearlyInput").checked,
            color: state.qcdColor,
            pinned: $("qcdPinnedInput").checked,
          }),
        });
        closeQuickCountdownModal();
        renderCountdownPopover();
        renderCountdownCard();
        showToast(`已添加倒数日「${name}」`);
      } catch (err) { showToast(err.message, true); }
    });

    document.addEventListener("contextmenu", (e) => {
      const tag = (e.target && e.target.tagName) || "";
      if (tag !== "INPUT" && tag !== "TEXTAREA") e.preventDefault();
    });

    document.addEventListener("click", (e) => {
      const ctx = $("dayContextMenu");
      if (!ctx.classList.contains("hidden") && !ctx.contains(e.target)) closeDayContextMenu();
      const dd = $("dayDetailPopover");
      if (!dd.classList.contains("hidden") && !dd.contains(e.target) && !$("quickCdBackdrop").contains(e.target)) closeDayDetailPopover();
      const alm = $("almanacPopover");
      if (!alm.classList.contains("hidden") && !alm.contains(e.target) && !$("todaySub").contains(e.target)) closeAlmanacPopover();
      const ym = $("ymPopover");
      if (!ym.classList.contains("hidden") && !ym.contains(e.target) && !$("monthPickerBtn").contains(e.target)) closeYMPopover();
      const wp = $("weatherPopover");
      if (!wp.classList.contains("hidden") && !wp.contains(e.target) && !$("weatherPill").contains(e.target)) {
        setWeatherCityPickerOpen(false);
        wp.classList.add("hidden");
        syncPopoverBackdrop();
      }
      const cp = $("countdownPopover");
      if (!cp.classList.contains("hidden") && !cp.contains(e.target) && !$("calCountdownPill").contains(e.target)) {
        closeDatePicker();
        cp.classList.add("hidden");
        syncPopoverBackdrop();
      }
      const wpk = $("workPopover");
      if (!wpk.classList.contains("hidden") && !wpk.contains(e.target) && !$("countdownCard").contains(e.target)) {
        closeWorkPopover();
      }
      const tp = $("wkTimePicker");
      if (!tp.classList.contains("hidden") && !tp.contains(e.target) && !$("wkStartBtn").contains(e.target) && !$("wkEndBtn").contains(e.target)) {
        closeTimePicker();
      }
      const ttp = $("todoTimePicker");
      if (!ttp.classList.contains("hidden") && !ttp.contains(e.target) && !$("todoForm").contains(e.target) && !$("ddTodoForm").contains(e.target)) {
        closeTodoTimePicker();
      }
    });

    $("calendarSection").addEventListener("wheel", (e) => {
      if (state.wheelLock || Math.abs(e.deltaY) < 12) return;
      state.wheelLock = true;
      setTimeout(() => { state.wheelLock = false; }, 160);
      closeTodoTimePicker();
      loadMonth(state.viewYear, state.viewMonth + (e.deltaY > 0 ? 1 : -1), true);
    }, { passive: true });

    $("pinBtn").addEventListener("click", async () => {
      try {
        state.settings = await api("/api/window/pin", { method: "POST", body: JSON.stringify({}) });
        renderHeader();
        showToast(state.settings.pinned ? "已钉住窗口" : "已取消钉住");
      } catch (e) { showToast(e.message, true); }
    });
    $("themeBtn").addEventListener("click", () => {
      const next = resolveIsLight(state.settings.theme) ? "dark" : "light";
      saveSettingsPatch({ theme: next }).catch((e) => showToast(e.message, true));
    });
    $("settingsBtn").addEventListener("click", () => {
      closeAllPopovers();
      renderWorkSettings();
      openDrawer("settings");
    });
    $("drawerCloseBtn").addEventListener("click", () => {
      if (state.drawerTab === "subs") switchDrawerTab("settings");
      else closeDrawer();
    });
    $("subsEntryRow").addEventListener("click", () => switchDrawerTab("subs"));
    $("openSubsBtn").addEventListener("click", (e) => {
      e.stopPropagation();
      switchDrawerTab("subs");
    });

    $("todoTimeToggle").addEventListener("click", (e) => {
      e.stopPropagation();
      openTodoTimePicker("agenda");
    });
    $("todoTime").addEventListener("click", (e) => {
      e.stopPropagation();
      if (state.ttpTarget !== "agenda") openTodoTimePicker("agenda");
    });
    $("todoTime").addEventListener("input", () => {
      const parsed = normalizeTodoTime($("todoTime").value);
      if (parsed && state.ttpTarget === "agenda") {
        const [h, m] = parsed.split(":").map(Number);
        state.ttpHour = h;
        state.ttpMin = m;
        highlightTodoTimePicker();
      }
    });
    $("todoTime").addEventListener("blur", () => {
      const raw = $("todoTime").value.trim();
      const parsed = normalizeTodoTime(raw);
      if (raw && parsed) $("todoTime").value = parsed;
    });
    $("todoForm").addEventListener("submit", (e) => { e.preventDefault(); submitTodo(); });
    const onTodoKeyDown = (e) => { if (e.key === "Enter" && !e.isComposing) { e.preventDefault(); submitTodo(); } };
    $("todoInput").addEventListener("keydown", onTodoKeyDown);
    $("todoTime").addEventListener("keydown", onTodoKeyDown);

    $("subForm").addEventListener("submit", async (e) => {
      e.preventDefault();
      const name = $("subName").value.trim(), url = $("subUrl").value.trim();
      if (!name || !url) return;
      const btn = $("subAddBtn"); btn.disabled = true; btn.textContent = "同步中...";
      try {
        const sub = await api("/api/subscriptions", { method: "POST", body: JSON.stringify({ name, url, color: state.selectedColor }) });
        state.subscriptions.push(sub);
        $("subName").value = ""; $("subUrl").value = "";
        renderSubscriptions();
        await loadMonth(state.viewYear, state.viewMonth);
        showToast(`已添加「${sub.name}」（${sub.eventCount} 条日程）`);
      } catch (err) { showToast(err.message, true); }
      finally { btn.disabled = false; btn.textContent = "添加并同步"; }
    });

    $("syncAllBtn").addEventListener("click", async () => {
      const btn = $("syncAllBtn"); btn.disabled = true; btn.textContent = "刷新中...";
      try {
        const res = await api("/api/subscriptions/sync", { method: "POST" });
        state.subscriptions = res.subscriptions || [];
        renderSubscriptions();
        await loadMonth(state.viewYear, state.viewMonth);
        showToast(res.error ? `部分失败：${res.error}` : `已同步 ${res.synced || 0} 个订阅`, !!res.error);
      } catch (e) { showToast(e.message, true); }
      finally { btn.disabled = false; btn.textContent = "全部刷新"; }
    });

    $("optShowSeconds").addEventListener("change", (e) => saveSettingsPatch({ showSeconds: e.target.checked }).catch((err) => showToast(err.message, true)));
    $("optShowCountdown").addEventListener("change", (e) => saveSettingsPatch({ showCountdown: e.target.checked }).catch((err) => showToast(err.message, true)));
    $("optWeatherEnabled").addEventListener("change", async (e) => {
      try {
        await saveSettingsPatch({ weatherEnabled: e.target.checked });
        if (e.target.checked && !state.weather) { state.weather = await api("/api/weather/refresh", { method: "POST" }); renderWeather(); }
      } catch (err) { showToast(err.message, true); }
    });
    $("dashOrderBtn").addEventListener("click", () => {
      const next = state.settings.dashOrder === "work_first" ? "weather_first" : "work_first";
      saveSettingsPatch({ dashOrder: next }).catch((err) => showToast(err.message, true));
    });
    document.querySelectorAll("#wpkStyleSeg .seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        saveSettingsPatch({ workCardStyle: btn.dataset.style }).catch((err) => showToast(err.message, true));
      });
    });
    document.querySelectorAll("#wpkTimeFmtSeg .seg-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        saveSettingsPatch({ workTimeFormat: btn.dataset.fmt }).catch((err) => showToast(err.message, true));
      });
    });
    $("optTakeover").addEventListener("change", (e) => saveSettingsPatch({ takeoverTaskbarClock: e.target.checked }).catch((err) => showToast(err.message, true)));
    $("optHotkey").addEventListener("change", (e) => saveSettingsPatch({ enableHotkey: e.target.checked }).catch((err) => showToast(err.message, true)));
    $("optAutostart").addEventListener("change", (e) => saveSettingsPatch({ autostart: e.target.checked }).catch((err) => showToast(err.message, true)));
    document.querySelectorAll("#themeSegmented .seg-btn").forEach((btn) => btn.addEventListener("click", () => saveSettingsPatch({ theme: btn.dataset.themeVal }).catch((err) => showToast(err.message, true))));
    document.querySelectorAll("#accentPicker .accent-swatch").forEach((btn) => btn.addEventListener("click", () => {
      const val = btn.dataset.accent;
      if (val === "custom") {
        if (state.customAccentOpen) closeCustomAccentPanel();
        else openCustomAccentPanel();
        return;
      }
      closeCustomAccentPanel();
      saveSettingsPatch({ accentColor: val }).catch((err) => showToast(err.message, true));
    }));
    $("capHueSlider").addEventListener("input", () => {
      const hex = hslToHex(Number($("capHueSlider").value), 72, 48);
      syncCustomAccentControls(hex);
      applyAccentPalette(hex, resolveIsLight(state.settings.theme));
      scheduleCustomAccentSave(hex);
    });
    $("capDoneBtn").addEventListener("click", closeCustomAccentPanel);
    document.querySelectorAll("#clockFmtSeg .seg-btn").forEach((btn) => btn.addEventListener("click", async () => {
      const preset = btn.dataset.preset;
      if (!preset) return;
      const segBtns = Array.from(document.querySelectorAll("#clockFmtSeg .seg-btn"));
      segBtns.forEach((b) => { b.disabled = true; });
      try {
        const res = await api("/api/system/clock-format", {
          method: "PUT",
          body: JSON.stringify({ preset }),
        });
        state.clockFormat = res;
        renderClockFormat();
        const msg = preset === "default"
          ? `已恢复默认格式：${res.preview}`
          : `已切换任务栏日期：${res.preview}`;
        showToast(msg);
      } catch (e) {
        showToast(e.message, true);
      } finally {
        segBtns.forEach((b) => { b.disabled = false; });
      }
    }));
    $("optTaskbarSeconds").addEventListener("change", async (e) => {
      const cb = e.target;
      const desired = cb.checked;
      cb.disabled = true;
      try {
        const res = await api("/api/system/clock-seconds", {
          method: "PUT",
          body: JSON.stringify({ showSeconds: desired }),
        });
        state.clockFormat = res;
        if (res.secondsLiveSupported) {
          state.appliedTaskbarSeconds = !!res.showSeconds;
          showToast(res.showSeconds ? "任务栏时钟已开启显示秒数" : "任务栏时钟已关闭显示秒数");
        } else if (needsExplorerRestartForSeconds(res)) {
          showToast(res.showSeconds ? "已开启任务栏秒数，点击「重启任务栏」立即生效" : "已关闭任务栏秒数，点击「重启任务栏」立即生效");
        } else {
          showToast("已还原任务栏秒数设置，无需重启任务栏");
        }
        renderClockFormat();
      } catch (err) {
        cb.checked = !desired;
        showToast(err.message, true);
      } finally {
        cb.disabled = false;
      }
    });
    $("restartExplorerBtn").addEventListener("click", async () => {
      const btn = $("restartExplorerBtn");
      btn.disabled = true;
      btn.textContent = "重启中...";
      try {
        await api("/api/system/restart-explorer", { method: "POST" });
        state.appliedTaskbarSeconds = !!(state.clockFormat && state.clockFormat.showSeconds);
        renderClockFormat();
        showToast("任务栏已重启，秒数设置已生效");
      } catch (err) {
        showToast(err.message, true);
      } finally {
        btn.disabled = false;
        btn.textContent = "重启任务栏";
      }
    });

    $("optAutoTimeSync").addEventListener("change", async (e) => {
      const cb = e.target;
      const desired = cb.checked;
      cb.disabled = true;
      try {
        const res = await api("/api/time/auto", {
          method: "PUT",
          body: JSON.stringify({ enabled: desired }),
        });
        state.settings = res.settings || state.settings;
        if (res.timeSync) state.timeSync = res.timeSync;
        renderSettingsControls();
        if (state.clockTimer !== null) { stopClockTimer(); startClockTimer(); } else { updateClock(); }
        if (desired) {
          const elevated = state.timeSync && state.timeSync.isElevated;
          showToast(elevated ? "已开启自动校时（管理员模式，免弹窗）" : "已开启自动校时（后台静默同步，后续免弹窗）");
        } else {
          showToast("已关闭自动校时");
        }
      } catch (err) {
        cb.checked = !desired;
        showToast(err.message, true);
      } finally {
        cb.disabled = false;
      }
    });

    $("syncTimeBtn").addEventListener("click", async () => {
      const btn = $("syncTimeBtn"); btn.disabled = true; btn.textContent = "校准中...";
      try {
        state.timeSync = await api("/api/time/sync", { method: "POST" });
        renderTimeSyncStatus();
        if (state.clockTimer !== null) { stopClockTimer(); startClockTimer(); } else { updateClock(); }
        showToast("系统时间已与网络校准");
      } catch (e) { showToast(e.message, true); }
      finally { btn.disabled = false; btn.textContent = "校准"; }
    });

    $("quitAppBtn").addEventListener("click", async () => { try { await api("/api/app/quit", { method: "POST" }); } catch {} });
    $("openRepoBtn").addEventListener("click", async () => {
      try {
        await api("/api/app/open-repo", { method: "POST" });
      } catch (e) {
        showToast(e.message, true);
      }
    });

    $("optAutoUpdate").addEventListener("change", (e) => {
      saveSettingsPatch({ autoUpdate: e.target.checked }).catch((err) => {
        showToast(err.message, true);
        renderSettingsControls();
      });
    });

    $("checkUpdateBtn").addEventListener("click", async () => {
      if (state.update && (state.update.hasUpdate || isUpdateBusy(state.update) || state.update.state === "ready")) {
        openUpdateModal();
        return;
      }
      const btn = $("checkUpdateBtn");
      btn.disabled = true;
      btn.textContent = "检查中...";
      try {
        const st = await api("/api/update/check", { method: "POST" });
        state.update = st;
        renderUpdateState();
        if (st && st.hasUpdate) {
          openUpdateModal();
        } else {
          showToast(`当前已是最新版本 (v${(st && st.currentVersion) || state.version})`);
        }
      } catch (e) {
        try {
          state.update = await api("/api/update/status");
        } catch {}
        renderUpdateState();
        showToast(e.message, true);
      } finally {
        btn.disabled = false;
        renderUpdateState();
      }
    });
    $("updCloseBtn").addEventListener("click", () => {
      if (state.update && state.update.state === "restarting") return;
      closeUpdateModal();
    });
    $("updateModalBackdrop").addEventListener("click", (e) => {
      if (e.target === $("updateModalBackdrop") && (!state.update || state.update.state !== "restarting")) {
        closeUpdateModal();
      }
    });
    $("updOpenReleaseBtn").addEventListener("click", async () => {
      try {
        await api("/api/update/open-release", { method: "POST" });
      } catch (e) {
        showToast(e.message, true);
      }
    });
    $("updApplyBtn").addEventListener("click", async () => {
      try {
        const st = await api("/api/update/apply", { method: "POST" });
        state.update = st;
        renderUpdateState();
        startUpdatePolling();
      } catch (e) {
        try { state.update = await api("/api/update/status"); } catch {}
        renderUpdateState();
        showToast(e.message, true);
      }
    });

    document.addEventListener("keydown", (e) => {
      const tag = (document.activeElement && document.activeElement.tagName) || "";
      const inInput = tag === "INPUT" || tag === "TEXTAREA";
      if (e.key === "Escape") {
        if (!$("updateModalBackdrop").classList.contains("hidden")) {
          if (!state.update || state.update.state !== "restarting") closeUpdateModal();
          return;
        }
        if (!$("quickCdBackdrop").classList.contains("hidden")) { closeQuickCountdownModal(); return; }
        if (!$("dayContextMenu").classList.contains("hidden")) { closeDayContextMenu(); return; }
        if (!$("todoTimePicker").classList.contains("hidden")) { closeTodoTimePicker(); return; }
        if (!$("almanacPopover").classList.contains("hidden")) { closeAlmanacPopover(); return; }
        if (!$("dayDetailPopover").classList.contains("hidden")) { closeDayDetailPopover(); return; }
        if (!$("wkTimePicker").classList.contains("hidden")) { closeTimePicker(); return; }
        if (!$("workPopover").classList.contains("hidden")) { closeWorkPopover(); return; }
        if (!$("cdDatePicker").classList.contains("hidden")) { closeDatePicker(); return; }
        if (!$("countdownPopover").classList.contains("hidden")) { closeDatePicker(); $("countdownPopover").classList.add("hidden"); syncPopoverBackdrop(); return; }
        if (!$("weatherPopover").classList.contains("hidden")) { setWeatherCityPickerOpen(false); $("weatherPopover").classList.add("hidden"); syncPopoverBackdrop(); return; }
        if (!$("ymPopover").classList.contains("hidden")) { closeYMPopover(); return; }
        if (state.drawerOpen) {
          if (state.drawerTab === "subs") switchDrawerTab("settings");
          else closeDrawer();
          return;
        }
        if (!inInput) { e.preventDefault(); api("/api/window/hide", { method: "POST" }).catch(() => {}); }
        return;
      }
      if (inInput || state.drawerOpen) return;
      if ((state.almanacOpen || state.dayDetailOpen) && (e.key === "ArrowLeft" || e.key === "ArrowRight")) {
        e.preventDefault();
        stepPopupDay(e.key === "ArrowLeft" ? -1 : 1);
        return;
      }
      if (e.key === "Home" || e.key === "t" || e.key === "T") { e.preventDefault(); jumpToToday(); }
      else if (e.key === "ArrowLeft" || e.key === "ArrowRight" || e.key === "ArrowUp" || e.key === "ArrowDown") {
        e.preventDefault();
        const delta = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7 }[e.key];
        const dt = parseDateStr(state.selectedDate || localDateStr());
        dt.setDate(dt.getDate() + delta);
        selectDate(localDateStr(dt), dt.getFullYear() !== state.viewYear || dt.getMonth() + 1 !== state.viewMonth);
      }
    });
  }

  function scheduleNextClockTick() {
    const now = new Date();
    const delay = Math.max(16, 1000 - now.getMilliseconds() + 4);
    state.clockTimer = setTimeout(() => {
      state.clockTimer = null;
      updateClock();
      scheduleNextClockTick();
    }, delay);
  }

  function startClockTimer() {
    if (state.clockTimer !== null) return;
    updateClock();
    scheduleNextClockTick();
  }

  function stopClockTimer() {
    if (state.clockTimer !== null) {
      clearTimeout(state.clockTimer);
      state.clockTimer = null;
    }
  }

  window.__onPopupHidden = () => {
    stopClockTimer();
    stopUpdatePolling();
    clearFestivalFx();
    resetToDefaultView(true);
  };

  window.__onPopupShown = async () => {
    resetToDefaultView(true);
    const shell = $("app");
    shell.classList.remove("entering");
    void shell.offsetWidth;
    shell.classList.add("entering");
    startClockTimer();
    if (isUpdateBusy(state.update)) startUpdatePolling();
    const nowStr = localDateStr();
    if (!state.today || state.today.date !== nowStr) {
      await refreshBootstrap();
      state.selectedDate = nowStr;
      await loadMonth(new Date().getFullYear(), new Date().getMonth() + 1);
    }
  };

  document.addEventListener("visibilitychange", () => {
    if (document.hidden) stopClockTimer();
    else startClockTimer();
  });

  window.__onBackendEvent = async (eventType) => {
    if (eventType === "settings_updated") {
      try { state.settings = await api("/api/settings"); renderSettingsControls(); } catch {}
    } else if (eventType === "system_theme_changed") {
      try {
        const st = await api("/api/system/theme");
        if (st) state.systemTheme = st;
        applyTheme(state.settings.theme);
      } catch {}
    } else if (eventType === "clock_format_changed") {
      try {
        const cf = await api("/api/system/clock-format");
        if (cf) {
          state.clockFormat = cf;
          renderClockFormat();
        }
      } catch {}
    } else if (eventType === "explorer_restarted") {
      try {
        const cf = await api("/api/system/clock-format");
        if (cf) {
          state.clockFormat = cf;
          state.appliedTaskbarSeconds = !!cf.showSeconds;
          renderClockFormat();
        }
      } catch {}
    } else if (eventType === "data_updated") {
      try { await refreshBootstrap(); await loadMonth(state.viewYear, state.viewMonth); } catch {}
    } else if (eventType === "update_status") {
      try {
        const st = await api("/api/update/status");
        if (st) {
          state.update = st;
          renderUpdateState();
        }
      } catch {}
    }
  };

  async function init() {
    updateClock();
    if (!document.hidden) startClockTimer();
    renderSwatches();
    bindEvents();
    const now = new Date();
    state.selectedDate = localDateStr(now);
    try {
      await refreshBootstrap();
      await loadMonth(now.getFullYear(), now.getMonth() + 1);
    } catch (e) { showToast(e.message, true); }
  }

  init();
})();
