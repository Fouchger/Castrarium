import { useUser } from '@app/hooks/useUser';

// Trimmed from upstream: only renders real warning strings the backend sends
// (none yet — no Plex/Jellyfin sync-health checks are wired up in this rewrite).
const UserWarnings = () => {
  const { user } = useUser();

  if (!user?.warnings || user.warnings.length === 0) {
    return null;
  }

  return (
    <div className="mb-6 space-y-2">
      {user.warnings.map((warning, i) => (
        <div
          key={`warning-${i}`}
          className="rounded-md border border-yellow-500 bg-yellow-500/10 px-4 py-2 text-sm text-yellow-800 dark:text-yellow-200"
        >
          {warning}
        </div>
      ))}
    </div>
  );
};

export default UserWarnings;
