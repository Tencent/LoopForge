import type { Host } from "./client";
const paths = {
  plus: "M5 12h14M12 5v14",
  arrow: "M4 12h15m-6-6 6 6-6 6",
  right: "m9 6 6 6-6 6",
  out: "M5 19 19 5M7 5h12v12",
  folder:
    "M3 19V5a1 1 0 0 1 1-1h5l2 3h9a1 1 0 0 1 1 1v11a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1Z",
  branch:
    "M8 6a2.5 2.5 0 1 0 0 .01M8 18a2.5 2.5 0 1 0 0 .01M21 6a2.5 2.5 0 1 0 0 .01M5.5 9v6M8 17c8 0 10-3 10-8",
  people:
    "M14 21v-1a6 6 0 0 0-12 0v1 M12 7a4 4 0 1 0-8 0 4 4 0 0 0 8 0M16 4c5 1 5 6 0 7M17 15q5 1 5 6",
  check: "M4 12l5 5 11-11",
  docs: "M5 3h14v18H5zM9 8h6m-6 4h6m-6 4h3",
  chat: "M21 11a9 8 0 0 1-9 8H4l1-3a9 8 0 1 1 16-5Z M8 10h8m-8 4h4",
  timer: "M22 12a10 10 0 1 0-20 0 10 10 0 1 0 20 0ZM12 6v6l4 2",
  flow: "M2 3h8v7H2zM14 14h8v7h-8zM6 10v5q0 3 3 3h5",
  plugin: "M3 3h7v7H3zM3 14h7v7H3zM14 14h7v7h-7zM14 6h7m-3.5-3.5v7",
  refresh:
    "M20 4v6h-6M4 20v-6h6M4 9a8.5 8.5 0 0 1 16 0M20 15a8.5 8.5 0 0 1-16 0",
};
export type SymbolName = keyof typeof paths;
export function Icon({ name }: { name: SymbolName }) {
  return (
    <svg
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d={paths[name]} />
    </svg>
  );
}
export function LoadState({
  error,
  retry,
  t,
}: {
  error?: string;
  retry: () => void;
  t: Host["t"];
}) {
  return error ? (
    <div className="ws-status" role="alert">
      {error}
      <button onClick={retry}>{t("重新加载", "Try again")}</button>
    </div>
  ) : (
    <div className="ws-status" role="status">
      {t("正在加载…", "Loading…")}
    </div>
  );
}
export function Landscape() {
  return (
    <svg
      className="ws-art"
      viewBox="0 0 420 200"
      preserveAspectRatio="xMaxYMax meet"
      fill="none"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="summit" x1="0" y1="0" x2=".5" y2="1">
          <stop stopColor="#8d9deb" />
          <stop offset="1" stopColor="#5d70d6" />
        </linearGradient>
        <linearGradient id="slope">
          <stop stopColor="#536ce5" />
          <stop offset="1" stopColor="#3243a9" />
        </linearGradient>
      </defs>
      <circle cx="328" cy="80" r="53" fill="#ffdaae" />
      <path
        d="M0 195Q53 159 104 167L197 87Q220 66 250 95L338 167Q390 110 420 129V200H0"
        fill="#c8d0fc"
      />
      <path
        d="M0 200Q120 167 170 140L261 70Q279 54 297 74L420 184V200"
        fill="url(#summit)"
      />
      <path
        d="m232 92 29-22q18-16 36 4l36 32-29-13-13 4-13-16-14 15-12-6Z"
        fill="#f7f9ff"
      />
      <path d="M115 200Q203 118 260 142T420 87V200Z" fill="url(#slope)" />
      <path d="M82 200Q175 132 240 174T420 149V200Z" fill="#8296f2" />
      <path
        d="M24 181Q122 199 168 113T276 56"
        stroke="currentColor"
        strokeDasharray="4 6"
        strokeWidth="1.6"
      />
      <circle
        cx="168"
        cy="113"
        r="6"
        fill="#fff"
        stroke="#5466db"
        strokeWidth="3"
      />
      <path d="M277 60V19" stroke="#39468a" strokeWidth="2" />
      <path d="M278 19l37 10-37 10Z" fill="#ef7450" />
    </svg>
  );
}
