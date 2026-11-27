const paths = {
  overview: `<rect x="3" y="3" width="5.5" height="5.5" rx="1.3"/><rect x="11.5" y="3" width="5.5" height="5.5" rx="1.3"/><rect x="3" y="11.5" width="5.5" height="5.5" rx="1.3"/><rect x="11.5" y="11.5" width="5.5" height="5.5" rx="1.3"/>`,
  proxies: `<circle cx="5" cy="12" r="2.2"/><circle cx="19" cy="6" r="2.2"/><circle cx="19" cy="18" r="2.2"/><path d="M7.2 11.2 16.8 6.8M7.2 12.8l9.6 4.4"/>`,
  profiles: `<path d="M4 6.5 12 3l8 3.5-8 3.5-8-3.5Z"/><path d="m4 11 8 3.5 8-3.5M4 15.5 12 19l8-3.5"/>`,
  connections: `<path d="M3 12h3l2.2-5 3.6 10 2.4-6 1.8 3h5"/>`,
  rules: `<path d="M4 6h16M4 12h10M4 18h13"/><circle cx="18" cy="12" r="1.2"/><circle cx="20" cy="18" r="1.2"/>`,
  providers: `<path d="m12 3 8 4.5v9L12 21l-8-4.5v-9L12 3Z"/><path d="m4 7.5 8 4.5 8-4.5M12 12v9"/>`,
  resources: `<ellipse cx="12" cy="5.5" rx="7" ry="3"/><path d="M5 5.5v6c0 1.7 3.1 3 7 3s7-1.3 7-3v-6M5 11.5v6c0 1.7 3.1 3 7 3s7-1.3 7-3v-6"/>`,
  logs: `<rect x="3.5" y="4.5" width="17" height="15" rx="3"/><path d="m7 9 2.5 2.5L7 14M12 14h5"/>`,
  settings: `<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.7 1.7 0 0 0 .34 1.88l.06.06-2.83 2.83-.06-.06A1.7 1.7 0 0 0 15 19.37a1.7 1.7 0 0 0-1 .63 1.7 1.7 0 0 0-.37 1.06V21h-4v-.09A1.7 1.7 0 0 0 8.6 19.4a1.7 1.7 0 0 0-1.88.34l-.06.06-2.83-2.83.06-.06A1.7 1.7 0 0 0 4.23 15a1.7 1.7 0 0 0-.63-1 1.7 1.7 0 0 0-1.06-.37H2.5v-4h.09A1.7 1.7 0 0 0 4.1 8.6a1.7 1.7 0 0 0-.34-1.88l-.06-.06 2.83-2.83.06.06A1.7 1.7 0 0 0 8.5 4.23a1.7 1.7 0 0 0 1-.63 1.7 1.7 0 0 0 .37-1.06V2.5h4v.09A1.7 1.7 0 0 0 15 4.1a1.7 1.7 0 0 0 1.88-.34l.06-.06 2.83 2.83-.06.06A1.7 1.7 0 0 0 19.37 8.5c.08.38.3.73.63 1 .3.26.68.4 1.06.4H21v4h-.09A1.7 1.7 0 0 0 19.4 15Z"/>`,
  play: `<path d="M8 5.6v12.8L18 12 8 5.6Z"/>`,
  stop: `<rect x="6.5" y="6.5" width="11" height="11" rx="2"/>`,
  refresh: `<path d="M20 8a8 8 0 1 0 .4 7M20 3v5h-5"/>`,
  search: `<circle cx="10.8" cy="10.8" r="6.4"/><path d="m16 16 4 4"/>`,
  plus: `<path d="M12 5v14M5 12h14"/>`,
  trash: `<path d="M4 7h16M9 7V4h6v3M7 7l1 13h8l1-13M10 11v5M14 11v5"/>`,
  download: `<path d="M12 3v12M7 10l5 5 5-5M4 19h16"/>`,
  upload: `<path d="M12 15V3M7 8l5-5 5 5M4 19h16"/>`,
  close: `<path d="m6 6 12 12M18 6 6 18"/>`,
  chevron: `<path d="m9 5 7 7-7 7"/>`,
  check: `<path d="m5 12 4.5 4.5L19 7"/>`,
  edit: `<path d="M4 20h4l10.5-10.5a2.1 2.1 0 0 0-3-3L5 17v3ZM14.5 6.5l3 3"/>`,
  file: `<path d="M6 3h8l4 4v14H6V3Z"/><path d="M14 3v4h4"/>`,
  folder: `<path d="M3.5 6.5h6l2 2H20.5v9.5h-17V6.5Z"/>`,
  shield: `<path d="M12 3 19 5.7v5.2c0 4-2.8 7.2-7 8.7-4.2-1.5-7-4.7-7-8.7V5.7L12 3Z"/><path d="m9 11.7 2 2 4-4"/>`,
  zap: `<path d="m13.5 2.8-9 11h7l-1 7.4 9-11h-7l1-7.4Z"/>`,
  globe: `<circle cx="12" cy="12" r="8.5"/><path d="M3.8 9h16.4M3.8 15h16.4M12 3.5c-4.5 4.4-4.5 12.6 0 17M12 3.5c4.5 4.4 4.5 12.6 0 17"/>`,
  external: `<path d="M14 4h6v6M20 4l-9 9"/><path d="M18 14v5H5V6h5"/>`,
  folderOpen: `<path d="M3.5 7h6l2 2h9l-2.3 9H4.5L3.5 7Z"/><path d="M3.5 7V4.5h6l1.5 2.5"/>`,
  sun: `<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>`,
  moon: `<path d="M20 15.2A8.5 8.5 0 0 1 8.8 4a8.5 8.5 0 1 0 11.2 11.2Z"/>`,
  more: `<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`,
  pause: `<path d="M8 5v14M16 5v14"/>`,
  arrowUp: `<path d="M12 19V5M6 11l6-6 6 6"/>`,
  arrowDown: `<path d="M12 5v14M6 13l6 6 6-6"/>`,
  server: `<rect x="3" y="4" width="18" height="6" rx="2"/><rect x="3" y="14" width="18" height="6" rx="2"/><path d="M7 7h.01M7 17h.01"/>`,
  info: `<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5M12 8h.01"/>`,
  key: `<circle cx="8" cy="15" r="3.5"/><path d="m10.5 12.5 7-7M15 5l2 2M13 7l2 2"/>`,
  restart: `<path d="M4 4v6h6M20 20v-6h-6"/><path d="M5.7 15A7 7 0 0 0 18 18M18.3 9A7 7 0 0 0 6 6"/>`,
  wifi: `<path d="M3 9a13 13 0 0 1 18 0M6.5 12.5a8 8 0 0 1 11 0M10 16a3 3 0 0 1 4 0"/><circle cx="12" cy="19" r=".8" fill="currentColor" stroke="none"/>`,
  sort: `<path d="M8 5v14M5 8l3-3 3 3M16 19V5M13 16l3 3 3-3"/>`,
  clock: `<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>`,
  locate: `<circle cx="12" cy="12" r="6"/><path d="M12 2v4M12 18v4M2 12h4M18 12h4"/><circle cx="12" cy="12" r="1.5" fill="currentColor" stroke="none"/>`,
  copy: `<rect x="8" y="8" width="11" height="12" rx="2"/><path d="M16 8V5H5v12h3"/>`,
  sidebar: `<rect x="3.5" y="4.5" width="17" height="15" rx="2.5"/><path d="M9 5v14"/><path d="M5.2 5.7h2.1v12.6H5.2z" fill="currentColor" stroke="none" opacity=".18"/>`,
  sliders: `<path d="M4 7h10M18 7h2M4 17h3M11 17h9"/><circle cx="16" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`,
};

export function icon(name, size = 16) {
  const body = paths[name] || paths.info;
  return `<svg viewBox="0 0 24 24" width="${size}" height="${size}" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="1.55" stroke-linecap="round" stroke-linejoin="round">${body}</svg>`;
}

export function hydrateIcons(root = document) {
  root.querySelectorAll("[data-icon]").forEach((element) => {
    element.innerHTML = icon(element.dataset.icon);
  });
}
