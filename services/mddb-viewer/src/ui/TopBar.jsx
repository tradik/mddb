import { LogOut, UserRound } from 'lucide-react';
import IconButton from './IconButton';
import { icon } from './styles';

/** The bar at the top of every screen behind the sign-in; `children` stand before the name of the person. */
export default function TopBar({ me, onSignOut, children }) {
  return (
    <header className="relative z-30 flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 border-b border-line bg-panel px-3 py-1">
      {children}
      {me && (
        <span className="ml-auto flex items-center gap-1.5 text-sm text-ink-soft">
          <UserRound {...icon} /><span className="sr-only">Signed in as</span> {me.username}
        </span>
      )}
      <IconButton icon={LogOut} label="Sign out" place="end" className={me ? '' : 'ml-auto'} onClick={onSignOut} />
    </header>
  );
}
