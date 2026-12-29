import React, { useState } from 'react';

export function RefreshButton({ children, onClick, ...props }: React.ComponentProps<'button'>) {
  const [turn, setTurn] = useState(0);
  return (
    <button type="button" className="btn-quiet" {...props} onClick={(event) => {
      setTurn((count) => count + 1);
      onClick?.(event);
    }}>
      <svg key={turn} className={turn ? 'refresh-spin' : undefined} aria-hidden="true"
        width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"
        strokeLinecap="round" strokeLinejoin="round">
        <path d="M21 4v6h-6M21 10a9 9 0 1 0-2 8" />
      </svg>
      {children}
    </button>
  );
}
