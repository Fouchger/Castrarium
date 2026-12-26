import MobileMenu from '@app/components/Layout/MobileMenu';
import SearchInput from '@app/components/Layout/SearchInput';
import Sidebar from '@app/components/Layout/Sidebar';
import UserDropdown from '@app/components/Layout/UserDropdown';
import UserWarnings from '@app/components/Layout/UserWarnings';
import { useUser } from '@app/hooks/useUser';
import { ArrowLeftIcon, Bars3BottomLeftIcon } from '@heroicons/react/24/solid';
import { useRouter } from 'next/router';
import { useEffect, useState } from 'react';
import useSWR from 'swr';

type LayoutProps = {
  children: React.ReactNode;
};

// Trimmed from upstream: no pull-to-refresh, issue tracker, or quota/version
// widgets — those subsystems aren't part of this rewrite's scope yet. The
// sidebar, header search bar, mobile bottom-tab bar and user menu are
// otherwise visually identical to Seerr's own Layout.
const Layout = ({ children }: LayoutProps) => {
  const [isSidebarOpen, setSidebarOpen] = useState(false);
  const [isScrolled, setIsScrolled] = useState(false);
  useUser();
  const router = useRouter();
  const { data: requestResponse } = useSWR<{ pending: number }>(
    '/api/v1/request/count',
    { revalidateOnMount: true }
  );

  useEffect(() => {
    const updateScrolled = () => {
      setIsScrolled(window.pageYOffset > 20);
    };
    window.addEventListener('scroll', updateScrolled, { passive: true });
    return () => window.removeEventListener('scroll', updateScrolled);
  }, []);

  return (
    <div className="flex h-full min-h-full min-w-0 bg-gray-100 dark:bg-gray-900">
      <div className="absolute top-0 h-64 w-full bg-gradient-to-bl from-gray-200 to-gray-100 dark:from-gray-800 dark:to-gray-900">
        <div className="relative inset-0 h-full w-full bg-gradient-to-t from-gray-100 to-transparent dark:from-gray-900" />
      </div>
      <Sidebar
        open={isSidebarOpen}
        setClosed={() => setSidebarOpen(false)}
        pendingRequestsCount={requestResponse?.pending ?? 0}
      />
      <div className="sm:hidden">
        <MobileMenu pendingRequestsCount={requestResponse?.pending ?? 0} />
      </div>

      <div className="relative mb-16 flex w-0 min-w-0 flex-1 flex-col lg:ml-64">
        <div
          className={`searchbar fixed left-0 right-0 top-0 z-10 flex flex-shrink-0 transition duration-300 ${
            isScrolled ? 'bg-gray-200/80 dark:bg-gray-700/80' : 'bg-transparent'
          } lg:left-64`}
          style={{
            backdropFilter: isScrolled ? 'blur(5px)' : undefined,
            WebkitBackdropFilter: isScrolled ? 'blur(5px)' : undefined,
          }}
        >
          <div className="flex flex-1 items-center justify-between px-4 md:pl-4 md:pr-4">
            {/* Visible at every width below `lg` (not just `sm` and up) so
                the full Sidebar nav stays reachable below 640px, where
                MobileMenu's own bottom bar only covers a handful of
                shortcuts (#292). */}
            <button
              className={`mr-2 text-gray-700 dark:text-white ${
                isScrolled ? 'opacity-90' : 'opacity-70'
              } transition duration-300 focus:outline-none lg:hidden`}
              aria-label="Open sidebar"
              onClick={() => setSidebarOpen(true)}
            >
              <Bars3BottomLeftIcon className="h-7 w-7" />
            </button>
            <button
              className={`mr-2 text-gray-700 dark:text-white ${
                isScrolled ? 'opacity-90' : 'opacity-70'
              } pwa-only transition duration-300 hover:text-gray-900 focus:text-gray-900 focus:outline-none dark:hover:text-white dark:focus:text-white`}
              onClick={() => router.back()}
            >
              <ArrowLeftIcon className="w-7" />
            </button>
            <SearchInput />
            <div className="flex items-center">
              <UserDropdown />
            </div>
          </div>
        </div>

        <main className="relative top-16 z-0 focus:outline-none" tabIndex={0}>
          <div className="mb-6">
            <div className="max-w-8xl mx-auto px-4">
              <UserWarnings />
              {children}
            </div>
          </div>
        </main>
      </div>
    </div>
  );
};

export default Layout;
