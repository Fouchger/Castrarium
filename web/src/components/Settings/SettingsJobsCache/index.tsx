import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Table from '@app/components/Common/Table';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { useState } from 'react';
import { FormattedRelativeTime, useIntl } from 'react-intl';
import useSWR from 'swr';

// Reuses this component's own leftover locale keys from the original
// upstream i18n port (en.json already had components.Settings.
// SettingsJobsCache.* for every upstream job/cache/DNS-cache/image-cache
// label) rather than inventing new ones — same approach as SettingsAbout.
// Only the keys this trimmed-down page actually uses are referenced here;
// job-schedule editing, DNS cache and image cache have no backing data in
// this codebase (see issue #184) and are deliberately left out.
const messages = defineMessages('components.Settings.SettingsJobsCache', {
  jobs: 'Jobs',
  jobsDescription:
    'Castrarium performs certain maintenance tasks as regularly-scheduled jobs, but they can also be manually triggered below.',
  jobname: 'Job Name',
  jobtype: 'Type',
  nextexecution: 'Next Execution',
  process: 'Process',
  runnow: 'Run Now',
  jobstarted: '{jobname} started.',
  cache: 'Cache',
  cacheDescription:
    'Castrarium caches requests to external API endpoints to optimize performance and avoid making unnecessary API calls.',
  cachename: 'Cache Name',
  hits: 'Hits',
  misses: 'Misses',
  cachekeys: 'Total Keys',
  flushcache: 'Flush Cache',
  cacheflushed: '{cachename} cache flushed.',
});

interface Job {
  id: string;
  name: string;
  running: boolean;
  nextRunAt: string;
}

interface CacheStats {
  id: string;
  name: string;
  hits: number;
  misses: number;
  keys: number;
}

const SettingsJobsCache = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data: jobs, mutate: mutateJobs } = useSWR<Job[]>(
    '/api/v1/settings/jobs',
    { refreshInterval: 5000 }
  );
  const { data: caches, mutate: mutateCaches } = useSWR<CacheStats[]>(
    '/api/v1/settings/cache',
    { refreshInterval: 10000 }
  );
  const [runningJobId, setRunningJobId] = useState<string | null>(null);
  const [flushingCacheId, setFlushingCacheId] = useState<string | null>(null);

  const runJob = async (job: Job) => {
    setRunningJobId(job.id);
    try {
      await axios.post(`/api/v1/settings/jobs/${job.id}/run`);
      await mutateJobs();
      addToast(intl.formatMessage(messages.jobstarted, { jobname: job.name }), {
        appearance: 'success',
        autoDismiss: true,
      });
    } catch {
      addToast(intl.formatMessage(globalMessages.error), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setRunningJobId(null);
    }
  };

  const flushCache = async (cache: CacheStats) => {
    setFlushingCacheId(cache.id);
    try {
      await axios.post(`/api/v1/settings/cache/${cache.id}/flush`);
      await mutateCaches();
      addToast(
        intl.formatMessage(messages.cacheflushed, { cachename: cache.name }),
        { appearance: 'success', autoDismiss: true }
      );
    } catch {
      addToast(intl.formatMessage(globalMessages.error), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setFlushingCacheId(null);
    }
  };

  return (
    <>
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.jobs)}</h3>
        <p className="description">
          {intl.formatMessage(messages.jobsDescription)}
        </p>
      </div>
      {!jobs ? (
        <LoadingSpinner />
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.jobname)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.jobtype)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.nextexecution)}</Table.TH>
              <Table.TH className="w-1/12 min-w-[12rem] whitespace-nowrap text-right" />
            </tr>
          </thead>
          <Table.TBody>
            {jobs.map((job) => (
              <tr key={job.id}>
                <Table.TD>{job.name}</Table.TD>
                <Table.TD>
                  <Badge badgeType="primary">
                    {intl.formatMessage(messages.process)}
                  </Badge>
                </Table.TD>
                <Table.TD>
                  {job.running ? (
                    <Badge badgeType="warning">
                      {intl.formatMessage(globalMessages.processing)}
                    </Badge>
                  ) : (
                    <FormattedRelativeTime
                      value={Math.round(
                        (new Date(job.nextRunAt).getTime() - Date.now()) / 1000
                      )}
                      numeric="auto"
                      updateIntervalInSeconds={60}
                    />
                  )}
                </Table.TD>
                <Table.TD alignText="right">
                  <Button
                    buttonType="primary"
                    disabled={job.running || runningJobId === job.id}
                    onClick={() => runJob(job)}
                  >
                    {intl.formatMessage(messages.runnow)}
                  </Button>
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}

      <div className="mb-6 mt-10">
        <h3 className="heading">{intl.formatMessage(messages.cache)}</h3>
        <p className="description">
          {intl.formatMessage(messages.cacheDescription)}
        </p>
      </div>
      {!caches ? (
        <LoadingSpinner />
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.cachename)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.hits)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.misses)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.cachekeys)}</Table.TH>
              <Table.TH className="w-1/12 min-w-[12rem] whitespace-nowrap text-right" />
            </tr>
          </thead>
          <Table.TBody>
            {caches.map((cache) => (
              <tr key={cache.id}>
                <Table.TD>{cache.name}</Table.TD>
                <Table.TD>{cache.hits}</Table.TD>
                <Table.TD>{cache.misses}</Table.TD>
                <Table.TD>{cache.keys}</Table.TD>
                <Table.TD alignText="right">
                  <Button
                    buttonType="danger"
                    disabled={flushingCacheId === cache.id}
                    onClick={() => flushCache(cache)}
                  >
                    {intl.formatMessage(messages.flushcache)}
                  </Button>
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}
    </>
  );
};

export default SettingsJobsCache;
