interface LegacyLayoutBannerProps {
  count: number;
}

// LegacyLayoutBanner warns that some task files still lie directly in
// .backlog/tasks/, the layout used before tasks were split into a folder per
// status. Those tasks are still shown and editable; the banner only says how
// to move them, the same advice the CLI prints on stderr.
export function LegacyLayoutBanner({ count }: LegacyLayoutBannerProps) {
  if (count <= 0) return null;
  return (
    <div className="legacy-layout-banner" role="status">
      <strong>Old file layout.</strong> {count} task {count === 1 ? "file lies" : "files lie"} directly in{" "}
      <code>.backlog/tasks/</code>; tasks now live in a folder per status. Run{" "}
      <code>backlog validate --fix</code> to move {count === 1 ? "it" : "them"}.
    </div>
  );
}
