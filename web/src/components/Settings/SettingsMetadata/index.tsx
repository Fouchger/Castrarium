import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import MetadataSelector, {
  MetadataProviderType,
} from '@app/components/MetadataSelector';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon, BeakerIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Form, Formik } from 'formik';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Settings', {
  metadataProviderSettings: 'Metadata Providers',
  general: 'General',
  settings: 'Settings',
  seriesMetadataProvider: 'Series metadata provider',
  animeMetadataProvider: 'Anime metadata provider',
  metadataSettings: 'Settings for metadata provider',
  notTested: 'Not Tested',
  failed: 'Does not work',
  operational: 'Operational',
  providerStatus: 'Metadata Provider Status',
  chooseProvider: 'Choose metadata providers for different content types',
  metadataProviderSelection: 'Metadata Provider Selection',
  tmdbProviderDoesnotWork:
    'TMDB provider does not work, please select another metadata provider',
  tvdbProviderDoesnotWork:
    'TVDB provider does not work, please select another metadata provider',
  allChosenProvidersAreOperational:
    'All chosen metadata providers are operational',
  connectionTestFailed: 'Connection test failed',
  failedToSaveMetadataSettings: 'Failed to save metadata provider settings',
  metadataSettingsSaved: 'Metadata provider settings saved',
});

type ProviderStatus = 'ok' | 'not tested' | 'failed';

interface ProviderResponse {
  tvdb: ProviderStatus;
  tmdb: ProviderStatus;
}

interface MetadataValues {
  tv: MetadataProviderType;
  anime: MetadataProviderType;
}

interface MetadataSettingsData {
  metadata: MetadataValues;
}

const SettingsMetadata = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [isTesting, setIsTesting] = useState(false);
  const defaultStatus: ProviderResponse = {
    tmdb: 'not tested',
    tvdb: 'not tested',
  };
  const [providerStatus, setProviderStatus] =
    useState<ProviderResponse>(defaultStatus);

  const { data, error } = useSWR<MetadataSettingsData>(
    '/api/v1/settings/metadatas',
    async (url: string) => {
      const response = await axios.get<{
        tv: MetadataProviderType;
        anime: MetadataProviderType;
      }>(url);
      return {
        metadata: { tv: response.data.tv, anime: response.data.anime },
      };
    }
  );

  const mapStatusValue = (status: string): ProviderStatus => {
    if (status === 'ok') return 'ok';
    if (status === 'failed') return 'failed';
    return 'not tested';
  };

  const testConnection = async (
    values: MetadataValues
  ): Promise<ProviderResponse> => {
    const useTmdb =
      values.tv === MetadataProviderType.TMDB ||
      values.anime === MetadataProviderType.TMDB;
    const useTvdb =
      values.tv === MetadataProviderType.TVDB ||
      values.anime === MetadataProviderType.TVDB;

    try {
      const response = await axios.post<{
        success: boolean;
        tests: ProviderResponse;
      }>('/api/v1/settings/metadatas/test', { tmdb: useTmdb, tvdb: useTvdb });

      const newStatus: ProviderResponse = {
        tmdb: useTmdb ? mapStatusValue(response.data.tests.tmdb) : 'not tested',
        tvdb: useTvdb ? mapStatusValue(response.data.tests.tvdb) : 'not tested',
      };
      setProviderStatus(newStatus);
      return newStatus;
    } catch (err) {
      if (axios.isAxiosError(err) && err.response?.data) {
        const errorData = err.response.data as { tests?: ProviderResponse };
        if (errorData.tests) {
          const newStatus: ProviderResponse = {
            tmdb: useTmdb
              ? mapStatusValue(errorData.tests.tmdb)
              : 'not tested',
            tvdb: useTvdb
              ? mapStatusValue(errorData.tests.tvdb)
              : 'not tested',
          };
          setProviderStatus(newStatus);
          return newStatus;
        }
      }
      throw new Error('Failed to test connection', { cause: err });
    }
  };

  const saveSettings = async (
    values: MetadataValues
  ): Promise<MetadataSettingsData> => {
    try {
      const response = await axios.put<{
        success: boolean;
        tv: MetadataProviderType;
        anime: MetadataProviderType;
        tests?: ProviderResponse;
      }>('/api/v1/settings/metadatas', { tv: values.tv, anime: values.anime });

      if (response.data.tests) {
        setProviderStatus({
          tmdb: mapStatusValue(response.data.tests.tmdb),
          tvdb: mapStatusValue(response.data.tests.tvdb),
        });
      }

      return {
        metadata: { tv: response.data.tv, anime: response.data.anime },
      };
    } catch (err) {
      if (axios.isAxiosError(err) && err.response?.data) {
        const errorData = err.response.data as { tests?: ProviderResponse };
        if (errorData.tests) {
          setProviderStatus({
            tmdb: mapStatusValue(errorData.tests.tmdb),
            tvdb: mapStatusValue(errorData.tests.tvdb),
          });
        }
      }
      throw new Error('Failed to save Metadata settings', { cause: err });
    }
  };

  const getStatusClass = (status: ProviderStatus): string => {
    switch (status) {
      case 'ok':
        return 'text-green-500';
      case 'not tested':
        return 'text-yellow-500';
      case 'failed':
        return 'text-red-500';
    }
  };

  const getStatusMessage = (status: ProviderStatus): string => {
    switch (status) {
      case 'ok':
        return intl.formatMessage(messages.operational);
      case 'not tested':
        return intl.formatMessage(messages.notTested);
      case 'failed':
        return intl.formatMessage(messages.failed);
    }
  };

  const getBadgeType = (
    status: ProviderStatus
  ): 'warning' | 'success' | 'danger' => {
    switch (status) {
      case 'ok':
        return 'success';
      case 'not tested':
        return 'warning';
      case 'failed':
        return 'danger';
    }
  };

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  const initialValues: MetadataValues = data?.metadata || {
    tv: MetadataProviderType.TMDB,
    anime: MetadataProviderType.TMDB,
  };

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.general),
          intl.formatMessage(globalMessages.settings),
        ]}
      />

      <div className="mb-6">
        <h3 className="heading">
          {intl.formatMessage(messages.metadataProviderSettings)}
        </h3>
        <p className="description">
          {intl.formatMessage(messages.metadataSettings)}
        </p>
      </div>

      <div className="mb-6 rounded-lg bg-gray-100 p-4 dark:bg-gray-800">
        <h4 className="mb-3 text-lg font-medium">
          {intl.formatMessage(messages.providerStatus)}
        </h4>
        <div className="flex flex-col space-y-3">
          <div className="flex items-center">
            <span className="mr-2 w-24">TheMovieDB:</span>
            <span className={`text-sm ${getStatusClass(providerStatus.tmdb)}`}>
              <Badge badgeType={getBadgeType(providerStatus.tmdb)}>
                {getStatusMessage(providerStatus.tmdb)}
              </Badge>
            </span>
          </div>
          <div className="flex items-center">
            <span className="mr-2 w-24">TheTVDB:</span>
            <span className={`text-sm ${getStatusClass(providerStatus.tvdb)}`}>
              <Badge badgeType={getBadgeType(providerStatus.tvdb)}>
                {getStatusMessage(providerStatus.tvdb)}
              </Badge>
            </span>
          </div>
        </div>
      </div>

      <div className="section">
        <Formik
          initialValues={{ metadata: initialValues }}
          onSubmit={async (values) => {
            try {
              const result = await saveSettings(values.metadata);
              if (data) {
                data.metadata = result.metadata;
              }
              addToast(intl.formatMessage(messages.metadataSettingsSaved), {
                appearance: 'success',
                autoDismiss: true,
              });
            } catch {
              addToast(
                intl.formatMessage(messages.failedToSaveMetadataSettings),
                { appearance: 'error', autoDismiss: true }
              );
            }
          }}
        >
          {({ isSubmitting, isValid, values, setFieldValue }) => (
            <Form className="section">
              <div className="mb-6">
                <h2 className="heading">
                  {intl.formatMessage(messages.metadataProviderSelection)}
                </h2>
                <p className="description">
                  {intl.formatMessage(messages.chooseProvider)}
                </p>
              </div>

              <div className="form-row">
                <label htmlFor="tv-metadata-provider" className="checkbox-label">
                  <span className="mr-2">
                    {intl.formatMessage(messages.seriesMetadataProvider)}
                  </span>
                </label>
                <div className="form-input-area">
                  <MetadataSelector
                    testId="tv-metadata-provider-selector"
                    value={values.metadata.tv}
                    onChange={(value) => setFieldValue('metadata.tv', value)}
                    isDisabled={isSubmitting}
                  />
                </div>
              </div>

              <div className="form-row">
                <label
                  htmlFor="anime-metadata-provider"
                  className="checkbox-label"
                >
                  <span className="mr-2">
                    {intl.formatMessage(messages.animeMetadataProvider)}
                  </span>
                </label>
                <div className="form-input-area">
                  <MetadataSelector
                    testId="anime-metadata-provider-selector"
                    value={values.metadata.anime}
                    onChange={(value) => setFieldValue('metadata.anime', value)}
                    isDisabled={isSubmitting}
                  />
                </div>
              </div>

              <div className="actions">
                <div className="flex justify-end">
                  <span className="ml-3 inline-flex rounded-md shadow-sm">
                    <Button
                      buttonType="warning"
                      type="button"
                      disabled={isSubmitting || !isValid}
                      onClick={async () => {
                        setIsTesting(true);
                        try {
                          const resp = await testConnection(values.metadata);
                          if (resp.tvdb === 'failed') {
                            addToast(
                              intl.formatMessage(
                                messages.tvdbProviderDoesnotWork
                              ),
                              { appearance: 'error', autoDismiss: true }
                            );
                          } else if (resp.tmdb === 'failed') {
                            addToast(
                              intl.formatMessage(
                                messages.tmdbProviderDoesnotWork
                              ),
                              { appearance: 'error', autoDismiss: true }
                            );
                          } else {
                            addToast(
                              intl.formatMessage(
                                messages.allChosenProvidersAreOperational
                              ),
                              { appearance: 'success', autoDismiss: true }
                            );
                          }
                        } catch {
                          addToast(
                            intl.formatMessage(messages.connectionTestFailed),
                            { appearance: 'error', autoDismiss: true }
                          );
                        } finally {
                          setIsTesting(false);
                        }
                      }}
                    >
                      <BeakerIcon />
                      <span>
                        {isTesting
                          ? intl.formatMessage(globalMessages.testing)
                          : intl.formatMessage(globalMessages.test)}
                      </span>
                    </Button>
                  </span>

                  <span className="ml-3 inline-flex rounded-md shadow-sm">
                    <Button
                      buttonType="primary"
                      type="submit"
                      disabled={isSubmitting || !isValid || isTesting}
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
            </Form>
          )}
        </Formik>
      </div>
    </>
  );
};

export default SettingsMetadata;
