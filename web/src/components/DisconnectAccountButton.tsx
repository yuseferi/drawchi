import { X } from 'lucide-react';

export default function DisconnectAccountButton({ name, disabled, onDisconnect, icon = false, confirm = true }: { name: string; disabled: boolean; onDisconnect: () => void; icon?: boolean; confirm?: boolean }) {
  return <button type="button" className={icon ? 'icon-button wizard-disconnect' : undefined} aria-label={`Disconnect ${name}`} title={icon ? `Disconnect ${name}` : undefined} disabled={disabled} onClick={() => {
    if (!confirm || window.confirm(`Disconnect ${name}? Linked drawings will remain in place.`)) onDisconnect();
  }}>{icon ? <X size={18} aria-hidden="true"/> : 'Disconnect'}</button>;
}
