import { useEffect, useState } from "react";
import { create } from "zustand";
import { toast } from "sonner";
import { getApi, hasApi } from "@/shared/lib/api";
import { applyUiChrome } from "@/shared/lib/theme-accent";
import type {
  AppSettings,
  CoreState,
  LogLine,
  ProfilesState,
  TrafficSnapshot,
} from "@/entities/mihomo/types";

/** A log line already parsed into display fields (plus the raw payload). */
export type NormalizedLog = {
  time: string;
  type: string;
  message: string;
  raw: string;
};

/** Parse mihomo structured log: time="..." level=info msg="..." */
export function normalizeLog(line: LogLine): NormalizedLog {
  const raw = (line.payload ?? "").replace(/\r/g, "").trim();
  let time = line.time?.trim() || "";
  let type = (line.type || "info").toLowerCase();
  let message = raw;

  const timeMatch = raw.match(/\btime="([^"]+)"/);
  if (timeMatch) {
    time = time || timeMatch[1];
  }

  const levelMatch = raw.match(/\blevel=(\w+)/i);
  if (levelMatch) {
    type = levelMatch[1].toLowerCase();
  }

  const msgMatch = raw.match(/\bmsg="((?:\\.|[^"\\])*)"/);
  if (msgMatch) {
    message = msgMatch[1].replace(/\\"/g, '"').replace(/\\n/g, "\n");
  } else if (timeMatch || levelMatch) {
    // strip structured fields, keep remainder
    message = raw
      .replace(/\btime="[^"]*"\s*/g, "")
      .replace(/\blevel=\w+\s*/gi, "")
      .replace(/\bmsg=/gi, "")
      .trim();
  }

  return {
    time: formatLogTime(time),
    type,
    message: message || raw || "—",
    raw,
  };
}

function formatLogTime(value: string): string {
  if (!value) return "—";
  // ISO-ish: 2026-07-17T00:01:22.873477000+08:00
  const iso = value.replace(
    /\.(\d{3})\d*(?=[Z+\-]|$)/,
    ".$1",
  );
  const d = new Date(iso);
  if (!Number.isNaN(d.getTime())) {
    const hh = String(d.getHours()).padStart(2, "0");
    const mm = String(d.getMinutes()).padStart(2, "0");
    const ss = String(d.getSeconds()).padStart(2, "0");
    return `${hh}:${mm}:${ss}`;
  }
  // already short?
  if (/^\d{1,2}:\d{2}/.test(value)) return value.slice(0, 8);
  return value.length > 12 ? value.slice(11, 19) || value.slice(0, 8) : value;
}

interface AppStore {
  ready: boolean;
  core: CoreState | null;
  settings: AppSettings | null;
  profiles: ProfilesState | null;
  traffic: TrafficSnapshot;
  trafficHistory: { t: number; up: number; down: number }[];
  logs: NormalizedLog[];
  init: () => Promise<void>;
  refreshCore: () => Promise<void>;
  refreshSettings: () => Promise<void>;
  refreshProfiles: () => Promise<void>;
  pushLog: (line: LogLine) => void;
  clearLogs: () => void;
  setTraffic: (t: TrafficSnapshot) => void;
  setCore: (s: CoreState) => void;
  setSettings: (s: AppSettings) => void;
  setProfiles: (p: ProfilesState) => void;
}

export const useAppStore = create<AppStore>((set, get) => ({
  ready: false,
  core: null,
  settings: null,
  profiles: null,
  traffic: { up: 0, down: 0 },
  trafficHistory: [],
  logs: [],
  init: async () => {
    const api = getApi();
    const [core, settings, profiles] = await Promise.all([
      api.getCoreState(),
      api.getSettings(),
      api.getProfiles(),
    ]);
    applyUiChrome({
      accentColor: settings.accentColor,
      textScale: settings.textScale,
    });
    set({ core, settings, profiles, ready: true });

    if (settings.checkUpdateOnLaunch) {
      void api
        .checkUpdate()
        .then((r) => {
          if (r.hasUpdate && r.latest) {
            toast.message(`mihomo ${r.latest}`, {
              description: r.htmlUrl || undefined,
            });
          }
        })
        .catch(() => undefined);
    }
  },
  refreshCore: async () => {
    set({ core: await getApi().getCoreState() });
  },
  refreshSettings: async () => {
    set({ settings: await getApi().getSettings() });
  },
  refreshProfiles: async () => {
    set({ profiles: await getApi().getProfiles() });
  },
  pushLog: (line) => {
    const stamped = {
      ...line,
      time: line.time || new Date().toISOString(),
      type: line.type || "info",
      payload: line.payload ?? "",
    };
    // split multi-line payloads so each row is one log line
    const parts = String(stamped.payload)
      .split(/\r?\n/)
      .map((s) => s.trimEnd())
      .filter((s) => s.length > 0);
    // normalize here once so consumers never re-parse
    if (parts.length <= 1) {
      const logs = [...get().logs, normalizeLog(stamped)].slice(-500);
      set({ logs });
      return;
    }
    const now = new Date().toISOString();
    const extras = parts.map((payload) =>
      normalizeLog({ ...stamped, payload, time: now }),
    );
    const logs = [...get().logs, ...extras].slice(-500);
    set({ logs });
  },
  clearLogs: () => set({ logs: [] }),
  setTraffic: (traffic) =>
    set((s) => ({
      traffic,
      trafficHistory: [
        ...s.trafficHistory,
        { t: Date.now(), up: traffic.up, down: traffic.down },
      ].slice(-60),
    })),
  setCore: (core) => set({ core }),
  setSettings: (settings) => {
    applyUiChrome({
      accentColor: settings.accentColor,
      textScale: settings.textScale,
    });
    set({ settings });
  },
  setProfiles: (profiles) => set({ profiles }),
}));

export function useAppBootstrap() {
  const init = useAppStore((s) => s.init);
  const setCore = useAppStore((s) => s.setCore);
  const setSettings = useAppStore((s) => s.setSettings);
  const pushLog = useAppStore((s) => s.pushLog);
  const setTraffic = useAppStore((s) => s.setTraffic);
  const ready = useAppStore((s) => s.ready);
  // Preload may attach the bridge after first render; poll until available.
  const [bridgeOk, setBridgeOk] = useState(() => hasApi());

  useEffect(() => {
    if (bridgeOk) return;
    const timer = window.setInterval(() => {
      if (hasApi()) {
        setBridgeOk(true);
        window.clearInterval(timer);
      }
    }, 500);
    return () => window.clearInterval(timer);
  }, [bridgeOk]);

  useEffect(() => {
    if (!bridgeOk) return;
    void init();
    const api = getApi();
    const off1 = api.onCoreState(setCore);
    const off2 = api.onSettingsChanged(setSettings);
    const off3 = api.onCoreLog(pushLog);
    // Traffic is pushed from the main process over IPC (WS with Authorization).
    // Renderer no longer opens a direct WebSocket to avoid secret/header issues.
    const off4 = api.onTraffic(setTraffic);
    return () => {
      off1();
      off2();
      off3();
      off4();
    };
  }, [bridgeOk, init, setCore, setSettings, pushLog, setTraffic]);

  return { ready, bridgeOk };
}
