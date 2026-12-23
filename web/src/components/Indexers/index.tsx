// Indexers list page: built against Prowlarr (https://github.com/Prowlarr/Prowlarr,
// develop branch) as the reference implementation, but as a module inside
// Castrarium rather than a separate app — it talks to this app's own
// /api/v1/indexer backend (a generic Torznab/Newznab client; see
// internal/indexers), reuses Castrarium's existing Table/Modal/Button/Badge
// components, and sits under the shared IndexersLayout sub-nav (see #75).
import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import Table from '@app/components/Common/Table';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { Transition } from '@headlessui/react';
import { PlusIcon, ServerStackIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.Indexers', {
  noIndexers: "No indexers found, to get started you'll want to add a new indexer.",
  addIndexer: 'Add Indexer',
  editIndexer: 'Edit Indexer',
  name: 'Name',
  protocol: 'Protocol',
  priority: 'Priority',
  categories: 'Categories',
  categoriesTip: 'Comma-separated Torznab category IDs, e.g. 5000,5070',
  baseUrl: 'URL',
  apiPath: 'API Path',
  apiKey: 'API Key',
  enabled: 'Enabled',
  statusEnabled: 'Enabled',
  statusDisabled: 'Disabled',
  torrent: 'Torrent',
  usenet: 'Usenet',
  test: 'Test',
  testing: 'Testing…',
  testSuccess: 'Indexer test succeeded.',
  testFailure: 'Indexer test failed: {error}',
  saveSuccess: 'Indexer saved successfully!',
  saveFailure: 'Something went wrong while saving the indexer.',
  deleteIndexer: 'Delete Indexer',
  deleteConfirm: 'Are you sure you want to delete this indexer?',
  deleteSuccess: 'Indexer deleted successfully!',
  deleteFailure: 'Something went wrong while deleting the indexer.',
  validationName: 'You must provide a name',
  validationBaseUrl: 'You must provide a URL',
});

interface IndexerItem {
  id: number;
  name: string;
  enabled: boolean;
  protocol: 'torrent' | 'usenet';
  baseUrl: string;
  apiPath: string;
  apiKey?: string;
  categories: number[];
  priority: number;
}

interface IndexerFormValues {
  name: string;
  enabled: boolean;
  protocol: 'torrent' | 'usenet';
  baseUrl: string;
  apiPath: string;
  apiKey: string;
  categories: string;
  priority: number;
}

const emptyForm: IndexerFormValues = {
  name: '',
  enabled: true,
  protocol: 'torrent',
  baseUrl: '',
  apiPath: '/api',
  apiKey: '',
  categories: '',
  priority: 25,
};

const Indexers = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, error, mutate: revalidate } = useSWR<IndexerItem[]>('/api/v1/indexer');

  const [editModal, setEditModal] = useState<{ isOpen: boolean; indexer?: IndexerItem }>({
    isOpen: false,
  });
  const [deleteModal, setDeleteModal] = useState<{ isOpen: boolean; indexer?: IndexerItem }>({
    isOpen: false,
  });
  const [isDeleting, setDeleting] = useState(false);
  const [testingId, setTestingId] = useState<number | null>(null);

  const IndexerSchema = Yup.object().shape({
    name: Yup.string().required(intl.formatMessage(messages.validationName)),
    baseUrl: Yup.string().required(intl.formatMessage(messages.validationBaseUrl)),
  });

  const testIndexer = async (indexer: IndexerItem) => {
    setTestingId(indexer.id);
    try {
      await axios.post(`/api/v1/indexer/${indexer.id}/test`);
      addToast(intl.formatMessage(messages.testSuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
    } catch (e) {
      addToast(
        intl.formatMessage(messages.testFailure, {
          error: e?.response?.data?.message ?? 'unknown error',
        }),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setTestingId(null);
    }
  };

  const deleteIndexer = async () => {
    if (!deleteModal.indexer) {
      return;
    }
    setDeleting(true);
    try {
      await axios.delete(`/api/v1/indexer/${deleteModal.indexer.id}`);
      addToast(intl.formatMessage(messages.deleteSuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
      setDeleteModal({ isOpen: false });
    } catch {
      addToast(intl.formatMessage(messages.deleteFailure), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setDeleting(false);
      revalidate();
    }
  };

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  const indexers = data ?? [];

  return (
    <IndexersLayout>
      <Transition
        as="div"
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={editModal.isOpen}
      >
        <Formik<IndexerFormValues>
          key={editModal.indexer?.id ?? 'new'}
          initialValues={
            editModal.indexer
              ? {
                  name: editModal.indexer.name,
                  enabled: editModal.indexer.enabled,
                  protocol: editModal.indexer.protocol,
                  baseUrl: editModal.indexer.baseUrl,
                  apiPath: editModal.indexer.apiPath,
                  apiKey: editModal.indexer.apiKey ?? '',
                  categories: editModal.indexer.categories.join(','),
                  priority: editModal.indexer.priority,
                }
              : emptyForm
          }
          validationSchema={IndexerSchema}
          onSubmit={async (values) => {
            const body = {
              ...values,
              priority: Number(values.priority) || 25,
              categories: values.categories
                .split(',')
                .map((c) => parseInt(c.trim(), 10))
                .filter((c) => !isNaN(c)),
            };
            try {
              if (editModal.indexer) {
                await axios.put(`/api/v1/indexer/${editModal.indexer.id}`, body);
              } else {
                await axios.post('/api/v1/indexer', body);
              }
              addToast(intl.formatMessage(messages.saveSuccess), {
                appearance: 'success',
                autoDismiss: true,
              });
              setEditModal({ isOpen: false });
            } catch {
              addToast(intl.formatMessage(messages.saveFailure), {
                appearance: 'error',
                autoDismiss: true,
              });
            } finally {
              revalidate();
            }
          }}
        >
          {({ errors, touched, isSubmitting, isValid, values, setFieldValue, handleSubmit }) => (
            <Modal
              title={intl.formatMessage(
                editModal.indexer ? messages.editIndexer : messages.addIndexer
              )}
              onOk={() => handleSubmit()}
              okText={
                isSubmitting
                  ? intl.formatMessage(globalMessages.saving)
                  : intl.formatMessage(globalMessages.save)
              }
              okDisabled={isSubmitting || !isValid}
              okButtonType="primary"
              onCancel={() => setEditModal({ isOpen: false })}
            >
              <Form className="section">
                <div className="form-row">
                  <label htmlFor="name" className="text-label">
                    {intl.formatMessage(messages.name)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field id="name" name="name" type="text" />
                    </div>
                    {errors.name && touched.name && (
                      <div className="error">{errors.name}</div>
                    )}
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="protocol" className="text-label">
                    {intl.formatMessage(messages.protocol)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field as="select" id="protocol" name="protocol">
                        <option value="torrent">
                          {intl.formatMessage(messages.torrent)}
                        </option>
                        <option value="usenet">
                          {intl.formatMessage(messages.usenet)}
                        </option>
                      </Field>
                    </div>
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="baseUrl" className="text-label">
                    {intl.formatMessage(messages.baseUrl)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field id="baseUrl" name="baseUrl" type="text" inputMode="url" />
                    </div>
                    {errors.baseUrl && touched.baseUrl && (
                      <div className="error">{errors.baseUrl}</div>
                    )}
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="apiPath" className="text-label">
                    {intl.formatMessage(messages.apiPath)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field id="apiPath" name="apiPath" type="text" />
                    </div>
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="apiKey" className="text-label">
                    {intl.formatMessage(messages.apiKey)}
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <SensitiveInput as="field" id="apiKey" name="apiKey" type="text" />
                    </div>
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="categories" className="text-label">
                    <span>{intl.formatMessage(messages.categories)}</span>
                    <span className="label-tip">
                      {intl.formatMessage(messages.categoriesTip)}
                    </span>
                  </label>
                  <div className="form-input-area">
                    <div className="form-input-field">
                      <Field id="categories" name="categories" type="text" />
                    </div>
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="priority" className="text-label">
                    {intl.formatMessage(messages.priority)}
                  </label>
                  <div className="form-input-area">
                    <Field
                      id="priority"
                      name="priority"
                      type="text"
                      inputMode="numeric"
                      className="short"
                    />
                  </div>
                </div>
                <div className="form-row">
                  <label htmlFor="enabled" className="checkbox-label">
                    <span className="mr-2">{intl.formatMessage(messages.enabled)}</span>
                  </label>
                  <div className="form-input-area">
                    <Field
                      type="checkbox"
                      id="enabled"
                      name="enabled"
                      onChange={() => setFieldValue('enabled', !values.enabled)}
                    />
                  </div>
                </div>
              </Form>
            </Modal>
          )}
        </Formik>
      </Transition>

      <Transition
        as="div"
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={deleteModal.isOpen}
      >
        <Modal
          onOk={() => deleteIndexer()}
          okText={
            isDeleting
              ? intl.formatMessage(globalMessages.deleting)
              : intl.formatMessage(globalMessages.delete)
          }
          okDisabled={isDeleting}
          okButtonType="danger"
          onCancel={() => setDeleteModal({ isOpen: false })}
          title={intl.formatMessage(messages.deleteIndexer)}
          subTitle={deleteModal.indexer?.name}
        >
          {intl.formatMessage(messages.deleteConfirm)}
        </Modal>
      </Transition>

      <div className="mb-4 flex justify-end">
        <Button buttonType="primary" onClick={() => setEditModal({ isOpen: true })}>
          <PlusIcon />
          <span>{intl.formatMessage(messages.addIndexer)}</span>
        </Button>
      </div>

      {indexers.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-lg border border-dashed border-gray-600 px-4 py-16 text-center">
          <ServerStackIcon className="mb-4 h-12 w-12 text-gray-500" />
          <p className="mb-4 max-w-sm text-gray-400">
            {intl.formatMessage(messages.noIndexers)}
          </p>
          <Button buttonType="primary" onClick={() => setEditModal({ isOpen: true })}>
            <PlusIcon />
            <span>{intl.formatMessage(messages.addIndexer)}</span>
          </Button>
        </div>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.name)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.protocol)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.priority)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.categories)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.enabled)}</Table.TH>
              <Table.TH className="w-1/12 min-w-[16rem] whitespace-nowrap text-right" />
            </tr>
          </thead>
          <Table.TBody>
            {indexers.map((indexer) => (
              <tr key={`indexer-${indexer.id}`}>
                <Table.TD>{indexer.name}</Table.TD>
                <Table.TD>
                  <Badge badgeType={indexer.protocol === 'torrent' ? 'success' : 'warning'}>
                    {intl.formatMessage(
                      indexer.protocol === 'torrent' ? messages.torrent : messages.usenet
                    )}
                  </Badge>
                </Table.TD>
                <Table.TD>{indexer.priority}</Table.TD>
                <Table.TD>{indexer.categories.join(', ')}</Table.TD>
                <Table.TD>
                  <Badge badgeType={indexer.enabled ? 'success' : 'default'}>
                    {intl.formatMessage(
                      indexer.enabled ? messages.statusEnabled : messages.statusDisabled
                    )}
                  </Badge>
                </Table.TD>
                <Table.TD alignText="right">
                  <div className="grid grid-cols-1 gap-1 sm:grid-cols-3 sm:gap-2">
                    <Button
                      disabled={testingId === indexer.id}
                      onClick={() => testIndexer(indexer)}
                    >
                      {testingId === indexer.id
                        ? intl.formatMessage(messages.testing)
                        : intl.formatMessage(messages.test)}
                    </Button>
                    <Button
                      buttonType="warning"
                      onClick={() => setEditModal({ isOpen: true, indexer })}
                    >
                      {intl.formatMessage(globalMessages.edit)}
                    </Button>
                    <Button
                      buttonType="danger"
                      onClick={() => setDeleteModal({ isOpen: true, indexer })}
                    >
                      {intl.formatMessage(globalMessages.delete)}
                    </Button>
                  </div>
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}
    </IndexersLayout>
  );
};

export default Indexers;
