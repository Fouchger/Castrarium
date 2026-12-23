import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Settings.SettingsQbittorrentCategories', {
  heading: 'Categories',
  description:
    'Written directly to categories.json alongside qBittorrent.conf \u2014 qBittorrent\u2019s own WebUI API has no way to set a category\u2019s share limits, only its name and save path. Saving stops and restarts qBittorrent if it\u2019s running.',
  category: 'Category',
  savePath: 'Save Path',
  downloadPath: 'Download Path (blank = disabled)',
  ratioLimit: 'Ratio Limit',
  seedingTimeLimit: 'Seeding Time Limit (min)',
  inactiveSeedingTimeLimit: 'Inactive Seeding Time Limit (min)',
  shareLimitAction: 'On Limit Reached',
  limitHint: '-2 = use global default, -1 = no limit',
  saveSuccess: 'qBittorrent categories saved',
  saveFailure: 'Failed to save qBittorrent categories: {error}',
});

interface Category {
  download_path: string | null;
  inactive_seeding_time_limit: number;
  ratio_limit: number;
  save_path: string;
  seeding_time_limit: number;
  share_limit_action: string;
}

type Categories = Record<string, Category>;

const shareLimitActions = ['Default', 'Stop', 'Remove', 'RemoveWithContent', 'EnableSuperSeeding'];

const SettingsQbittorrentCategories = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<Categories>('/api/v1/settings/qbittorrent/categories');
  const [categories, setCategories] = useState<Categories | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const current = categories ?? data;
  if (!current) {
    return <LoadingSpinner />;
  }

  const updateCategory = (name: string, patch: Partial<Category>) => {
    setCategories({
      ...current,
      [name]: { ...current[name], ...patch },
    });
  };

  const names = Object.keys(current).sort((a, b) => a.localeCompare(b));

  return (
    <div className="section">
      <h4 className="text-lg font-medium">{intl.formatMessage(messages.heading)}</h4>
      <p className="description">{intl.formatMessage(messages.description)}</p>
      <p className="description">{intl.formatMessage(messages.limitHint)}</p>

      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-gray-400">
              <th className="px-2 py-1">{intl.formatMessage(messages.category)}</th>
              <th className="px-2 py-1">{intl.formatMessage(messages.savePath)}</th>
              <th className="px-2 py-1">{intl.formatMessage(messages.downloadPath)}</th>
              <th className="px-2 py-1">{intl.formatMessage(messages.ratioLimit)}</th>
              <th className="px-2 py-1">{intl.formatMessage(messages.seedingTimeLimit)}</th>
              <th className="px-2 py-1">
                {intl.formatMessage(messages.inactiveSeedingTimeLimit)}
              </th>
              <th className="px-2 py-1">{intl.formatMessage(messages.shareLimitAction)}</th>
            </tr>
          </thead>
          <tbody>
            {names.map((name) => {
              const category = current[name];
              return (
                <tr key={name} className="border-t border-gray-700">
                  <td className="px-2 py-1 font-mono text-xs">{name}</td>
                  <td className="px-2 py-1">
                    <input
                      type="text"
                      className="w-56"
                      value={category.save_path}
                      onChange={(e) => updateCategory(name, { save_path: e.target.value })}
                    />
                  </td>
                  <td className="px-2 py-1">
                    <input
                      type="text"
                      className="w-56"
                      value={category.download_path ?? ''}
                      onChange={(e) =>
                        updateCategory(name, { download_path: e.target.value || null })
                      }
                    />
                  </td>
                  <td className="px-2 py-1">
                    <input
                      type="number"
                      step="0.1"
                      className="short"
                      value={category.ratio_limit}
                      onChange={(e) =>
                        updateCategory(name, { ratio_limit: Number(e.target.value) })
                      }
                    />
                  </td>
                  <td className="px-2 py-1">
                    <input
                      type="number"
                      className="short"
                      value={category.seeding_time_limit}
                      onChange={(e) =>
                        updateCategory(name, { seeding_time_limit: Number(e.target.value) })
                      }
                    />
                  </td>
                  <td className="px-2 py-1">
                    <input
                      type="number"
                      className="short"
                      value={category.inactive_seeding_time_limit}
                      onChange={(e) =>
                        updateCategory(name, {
                          inactive_seeding_time_limit: Number(e.target.value),
                        })
                      }
                    />
                  </td>
                  <td className="px-2 py-1">
                    <select
                      value={category.share_limit_action}
                      onChange={(e) =>
                        updateCategory(name, { share_limit_action: e.target.value })
                      }
                    >
                      {shareLimitActions.map((action) => (
                        <option key={action} value={action}>
                          {action}
                        </option>
                      ))}
                    </select>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>

      <div className="actions">
        <div className="flex justify-end">
          <span className="ml-3 inline-flex rounded-md shadow-sm">
            <Button
              buttonType="primary"
              type="button"
              disabled={isSubmitting}
              onClick={async () => {
                setIsSubmitting(true);
                try {
                  await axios.post('/api/v1/settings/qbittorrent/categories', current);
                  await mutate(current, false);
                  addToast(intl.formatMessage(messages.saveSuccess), {
                    appearance: 'success',
                    autoDismiss: true,
                  });
                } catch (e) {
                  const error = axios.isAxiosError(e)
                    ? e.response?.data?.message ?? e.message
                    : '';
                  addToast(intl.formatMessage(messages.saveFailure, { error }), {
                    appearance: 'error',
                    autoDismiss: true,
                  });
                } finally {
                  setIsSubmitting(false);
                }
              }}
            >
              <ArrowDownOnSquareIcon />
              <span>
                {isSubmitting
                  ? intl.formatMessage(globalMessages.saving)
                  : intl.formatMessage(globalMessages.save)}
              </span>
            </Button>
          </span>
        </div>
      </div>
    </div>
  );
};

export default SettingsQbittorrentCategories;
