import Button from '@app/components/Common/Button';
import FolderBrowser from '@app/components/Common/FolderBrowser';
import { ChevronRightIcon } from '@heroicons/react/24/solid';
import { Field, useFormikContext } from 'formik';
import { useState } from 'react';

interface PathFieldProps {
  id: string;
  name: string;
  // Only needed when this field lives inside another Modal: both portal
  // to document.body, so without this the outer modal's useClickOutside
  // sees a click inside FolderBrowser as "outside itself" and closes,
  // taking this field's own browser down with it. Set via the outer
  // Modal's backgroundClickable prop while the browser is open.
  onBrowserOpenChange?: (open: boolean) => void;
}

// A plain text Field plus a chevron that opens FolderBrowser to pick (or
// create) the folder instead of typing the container path by hand.
const PathField = ({ id, name, onBrowserOpenChange }: PathFieldProps) => {
  const { values, setFieldValue } = useFormikContext<Record<string, unknown>>();
  const [browserOpen, setBrowserOpen] = useState(false);
  const currentValue = values[name] as string | undefined;

  const setOpen = (open: boolean) => {
    setBrowserOpen(open);
    onBrowserOpenChange?.(open);
  };

  return (
    <>
      <div className="flex space-x-2">
        <Field type="text" id={id} name={name} className="flex-1" />
        <Button buttonType="default" type="button" onClick={() => setOpen(true)}>
          <ChevronRightIcon />
        </Button>
      </div>
      <FolderBrowser
        isOpen={browserOpen}
        initialPath={currentValue || undefined}
        onSelect={(path) => {
          setFieldValue(name, path);
          setOpen(false);
        }}
        onClose={() => setOpen(false)}
      />
    </>
  );
};

export default PathField;
