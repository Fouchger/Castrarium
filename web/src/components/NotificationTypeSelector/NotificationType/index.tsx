import type { NotificationItem } from '@app/components/NotificationTypeSelector';
import { hasNotificationType } from '@server/lib/notifications';

interface NotificationTypeProps {
  option: NotificationItem;
  currentTypes: number;
  onUpdate: (newTypes: number) => void;
}

const NotificationType = ({
  option,
  currentTypes,
  onUpdate,
}: NotificationTypeProps) => {
  return (
    <div className="relative mt-4 flex items-start first:mt-0">
      <div className="flex h-6 items-center">
        <input
          id={option.id}
          name="permissions"
          type="checkbox"
          onClick={() => {
            onUpdate(
              hasNotificationType(option.value, currentTypes)
                ? currentTypes - option.value
                : currentTypes + option.value
            );
          }}
          checked={hasNotificationType(option.value, currentTypes)}
          onChange={() => undefined}
        />
      </div>
      <div className="ml-3 text-sm leading-6">
        <label htmlFor={option.id} className="block" aria-label={option.name}>
          <div className="flex flex-col">
            <span className="font-medium text-gray-900 dark:text-white">{option.name}</span>
            <span className="font-normal text-gray-600 dark:text-gray-400">
              {option.description}
            </span>
          </div>
        </label>
      </div>
    </div>
  );
};

export default NotificationType;
