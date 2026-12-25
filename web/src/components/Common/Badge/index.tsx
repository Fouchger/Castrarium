import Link from 'next/link';
import React from 'react';

interface BadgeProps {
  badgeType?:
    | 'default'
    | 'primary'
    | 'danger'
    | 'warning'
    | 'success'
    | 'dark'
    | 'light';
  className?: string;
  href?: string;
  children: React.ReactNode;
}

const Badge = (
  { badgeType = 'default', className, href, children }: BadgeProps,
  ref?: React.Ref<HTMLElement>
) => {
  const badgeStyle = [
    'px-2 inline-flex text-xs leading-5 font-semibold rounded-full whitespace-nowrap',
  ];

  if (href) {
    badgeStyle.push('transition cursor-pointer !no-underline');
  } else {
    badgeStyle.push('cursor-default');
  }

  switch (badgeType) {
    case 'danger':
      badgeStyle.push(
        'badge-pattern-danger bg-red-600/80 border-red-500 border !text-red-100'
      );
      break;
    case 'warning':
      badgeStyle.push(
        'badge-pattern-warning bg-yellow-500/80 border-yellow-500 border !text-yellow-100'
      );
      break;
    case 'success':
      badgeStyle.push(
        'bg-green-500/80 border border-green-500 !text-green-100'
      );
      break;
    case 'dark':
      badgeStyle.push(
        'bg-gray-200 !text-gray-600 dark:bg-gray-900 dark:!text-gray-400'
      );
      break;
    case 'light':
      badgeStyle.push(
        'bg-gray-100 !text-gray-700 dark:bg-gray-700 dark:!text-gray-300'
      );
      break;
    default:
      badgeStyle.push(
        'bg-indigo-500/80 border border-indigo-500 !text-indigo-100'
      );
  }

  if (className) {
    badgeStyle.push(className);
  }

  if (href) {
    return (
      <Link
        href={href}
        className={badgeStyle.join(' ')}
        ref={ref as React.Ref<HTMLAnchorElement>}
      >
        {children}
      </Link>
    );
  }

  return (
    <span className={badgeStyle.join(' ')} ref={ref as React.Ref<HTMLSpanElement>}>
      {children}
    </span>
  );
};

export default React.forwardRef(Badge) as typeof Badge;
