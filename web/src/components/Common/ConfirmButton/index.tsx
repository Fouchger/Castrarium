// Ported verbatim from upstream.
import Button from '@app/components/Common/Button';
import useClickOutside from '@app/hooks/useClickOutside';
import { forwardRef, useRef, useState } from 'react';

interface ConfirmButtonProps {
  onClick: () => void;
  confirmText: React.ReactNode;
  className?: string;
  children: React.ReactNode;
}

const ConfirmButton = forwardRef<HTMLButtonElement, ConfirmButtonProps>(
  ({ onClick, children, confirmText, className }, parentRef) => {
    // ref wraps the whole button, not just one of the two inner panels, so
    // clicking either panel (including the armed "confirm" text) counts as
    // inside and never triggers the click-outside reset.
    const ref = useRef<HTMLDivElement>(null);
    const [isClicked, setIsClicked] = useState(false);
    useClickOutside(ref, () => setIsClicked(false));
    return (
      <div ref={ref} className={className}>
        <Button
          ref={parentRef}
          buttonType="danger"
          className="relative w-full overflow-hidden"
          onClick={(e) => {
            e.preventDefault();

            if (!isClicked) {
              setIsClicked(true);
            } else {
              onClick();
            }
          }}
        >
          <div
            className={`relative inset-0 flex h-full w-full transform-gpu items-center justify-center transition duration-300 ${
              isClicked ? '-translate-y-full opacity-0' : 'translate-y-0 opacity-100'
            }`}
          >
            {children}
          </div>
          <div
            className={`absolute inset-0 flex h-full w-full transform-gpu items-center justify-center transition duration-300 ${
              isClicked ? 'translate-y-0 opacity-100' : 'translate-y-full opacity-0'
            }`}
          >
            {confirmText}
          </div>
        </Button>
      </div>
    );
  }
);

ConfirmButton.displayName = 'ConfirmButton';

export default ConfirmButton;
