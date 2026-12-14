interface LegacyIdsBannerProps {
  count: number;
}

// LegacyIdsBanner warns that some tasks still carry a sequential number, which
// clashes when tasks are added on parallel branches. Those tasks are still
// shown and editable; the banner only says how to give them random
// identifiers, the same advice the CLI prints on stderr.
export function LegacyIdsBanner({ count }: LegacyIdsBannerProps) {
  if (count <= 0) return null;
  return (
    <div className="legacy-layout-banner" role="status">
      <strong>Sequential task numbers.</strong> {count} {count === 1 ? "task is" : "tasks are"} numbered
      sequentially, which clashes when tasks are added on parallel branches. Run <code>backlog migrate</code> to
      give {count === 1 ? "it a random identifier" : "them random identifiers"}.
    </div>
  );
}
