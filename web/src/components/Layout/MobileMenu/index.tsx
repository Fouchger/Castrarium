import Badge from '@app/components/Common/Badge';
import { menuMessages, navSections } from '@app/components/Layout/Sidebar';
import { Permission, useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import {
  ClockIcon,
  EllipsisHorizontalIcon,
  FilmIcon,
  SparklesIcon,
  TvIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline';
import {
  ClockIcon as FilledClockIcon,
  FilmIcon as FilledFilmIcon,
  SparklesIcon as FilledSparklesIcon,
  TvIcon as FilledTvIcon,
} from '@heroicons/react/24/solid';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { cloneElement, useState, type JSX } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Layout.MobileMenu', {
  more: 'More',
  close: 'Close',
});

interface MobileMenuProps {
  pendingRequestsCount: number;
}

interface MenuLink {
  href: string;
  svgIcon: JSX.Element;
  svgIconSelected: JSX.Element;
  messagesKey: keyof typeof menuMessages;
  activeRegExp: RegExp;
  requiredPermission?: Permission | Permission[];
  permissionType?: 'and' | 'or';
}

// The bar holds the most-used pages; "More" opens a panel with everything the
// sidebar offers, since the sidebar is hidden at this width.
const MobileMenu = ({ pendingRequestsCount }: MobileMenuProps) => {
  const intl = useIntl();
  const { hasPermission } = useUser();
  const router = useRouter();
  const [isOpen, setIsOpen] = useState(false);

  const menuLinks: MenuLink[] = [
    {
      href: '/',
      messagesKey: 'dashboard',
      svgIcon: <SparklesIcon className="h-6 w-6" />,
      svgIconSelected: <FilledSparklesIcon className="h-6 w-6" />,
      activeRegExp: /^\/(discover\/?)?$/,
    },
    {
      href: '/discover/movies',
      messagesKey: 'browsemovies',
      svgIcon: <FilmIcon className="h-6 w-6" />,
      svgIconSelected: <FilledFilmIcon className="h-6 w-6" />,
      activeRegExp: /^\/discover\/movies$/,
    },
    {
      href: '/discover/tv',
      messagesKey: 'browsetv',
      svgIcon: <TvIcon className="h-6 w-6" />,
      svgIconSelected: <FilledTvIcon className="h-6 w-6" />,
      activeRegExp: /^\/discover\/tv$/,
    },
    {
      href: '/requests',
      messagesKey: 'requests',
      svgIcon: <ClockIcon className="h-6 w-6" />,
      svgIconSelected: <FilledClockIcon className="h-6 w-6" />,
      activeRegExp: /^\/requests/,
    },
  ];

  const filteredLinks = menuLinks.filter(
    (link) =>
      !link.requiredPermission ||
      hasPermission(link.requiredPermission, {
        type: link.permissionType ?? 'and',
      })
  );

  return (
    <div className="fixed bottom-0 left-0 right-0 z-50">
      {isOpen && (
        <nav
          id="mobile-menu-panel"
          className="max-h-[70vh] overflow-y-auto border-t border-gray-300 bg-white px-6 py-4 text-gray-700 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100"
        >
          {navSections(hasPermission).map((section) => (
            <div key={section.titleKey} className="mb-4">
              <div className="mb-1 text-xs font-bold uppercase text-gray-500">
                {intl.formatMessage(menuMessages[section.titleKey])}
              </div>
              <div className="grid grid-cols-2 gap-x-4">
                {section.links.map((link) => (
                  <Link
                    key={link.href}
                    href={link.href}
                    onClick={() => setIsOpen(false)}
                    className={`flex items-center py-2 text-sm ${
                      router.pathname.match(link.activeRegExp)
                        ? 'text-indigo-500'
                        : ''
                    }`}
                  >
                    {link.svgIcon}
                    {intl.formatMessage(menuMessages[link.messagesKey])}
                  </Link>
                ))}
              </div>
            </div>
          ))}
        </nav>
      )}
      <div className="padding-bottom-safe border-t border-gray-300 bg-white/90 backdrop-blur dark:border-gray-600 dark:bg-gray-800/90">
        <div className="flex h-full items-center justify-between px-6 py-4 text-gray-700 dark:text-gray-100">
          {filteredLinks.map((link) => {
            const isActive = router.pathname.match(link.activeRegExp);
            return (
              <Link
                key={`mobile-menu-link-${link.href}`}
                href={link.href}
                className={`relative flex flex-col items-center space-y-1 ${
                  isActive ? 'text-indigo-500' : ''
                }`}
              >
                {cloneElement(isActive ? link.svgIconSelected : link.svgIcon, {
                  className: 'h-6 w-6',
                })}
                {link.href === '/requests' &&
                  pendingRequestsCount > 0 &&
                  hasPermission(Permission.MANAGE_REQUESTS) && (
                    <div className="absolute bottom-3 left-3">
                      <Badge
                        className={`flex ${
                          pendingRequestsCount > 99 ? 'w-6' : 'w-4'
                        } h-4 items-center justify-center !px-[5px] !py-[7px] text-[8px] ${
                          isActive
                            ? 'border-indigo-600 bg-gradient-to-br from-indigo-700 to-purple-700'
                            : 'border-indigo-500 bg-gradient-to-br from-indigo-600 to-purple-600'
                        }`}
                      >
                        {pendingRequestsCount > 99 ? '99+' : pendingRequestsCount}
                      </Badge>
                    </div>
                  )}
                <span className="text-[10px]">
                  {intl.formatMessage(menuMessages[link.messagesKey])}
                </span>
              </Link>
            );
          })}
          <button
            type="button"
            aria-expanded={isOpen}
            aria-controls="mobile-menu-panel"
            onClick={() => setIsOpen((open) => !open)}
            className="flex flex-col items-center space-y-1"
          >
            {isOpen ? (
              <XMarkIcon className="h-6 w-6" />
            ) : (
              <EllipsisHorizontalIcon className="h-6 w-6" />
            )}
            <span className="text-[10px]">
              {intl.formatMessage(isOpen ? messages.close : messages.more)}
            </span>
          </button>
        </div>
      </div>
    </div>
  );
};

export default MobileMenu;
