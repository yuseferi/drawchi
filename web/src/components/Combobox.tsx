import { useEffect, useRef, useState } from 'react';
import type { ReactNode } from 'react';
import { ChevronDown, LoaderCircle } from 'lucide-react';

export interface ComboOption {
  value: string;
  label: string;
  content?: ReactNode;
}

export default function Combobox({ id, value, placeholder, options, loading, describedBy, onChange, onSelect }: {
  id: string; value: string; placeholder: string; options: ComboOption[]; loading: boolean; describedBy?: string;
  onChange: (value: string) => void; onSelect: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [filter, setFilter] = useState(false);
  const [active, setActive] = useState(-1);
  const input = useRef<HTMLInputElement>(null);
  const listId = `${id}-options`;
  const visible = filter ? options.filter((option) => option.label.toLowerCase().includes(value.toLowerCase())) : options;
  const expanded = open && visible.length > 0;
  useEffect(() => { setActive(-1); }, [value, options]);
  useEffect(() => {
    if (expanded && active >= 0) document.getElementById(`${listId}-${active}`)?.scrollIntoView({ block: 'nearest' });
  }, [active, expanded, listId]);
  const select = (option: ComboOption) => { onSelect(option.value); setOpen(false); setFilter(false); setActive(-1); input.current?.focus(); };
  return <div className="combo" onBlur={(event) => { if (!event.currentTarget.contains(event.relatedTarget)) { setOpen(false); setFilter(false); } }}>
    <div className="combo-input"><input ref={input} id={id} role="combobox" aria-autocomplete="list" aria-expanded={expanded} aria-controls={expanded ? listId : undefined} aria-activedescendant={expanded && active >= 0 && active < visible.length ? `${listId}-${active}` : undefined} aria-describedby={describedBy} autoComplete="off" autoCapitalize="none" spellCheck={false} value={value} placeholder={placeholder} onFocus={() => { setOpen(true); setFilter(false); }} onChange={(event) => { onChange(event.target.value); setOpen(true); setFilter(true); setActive(-1); }} onKeyDown={(event) => {
      if (event.key === 'Escape' && open) { event.preventDefault(); event.stopPropagation(); setOpen(false); return; }
      if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
        event.preventDefault(); setOpen(true);
        if (!open) setFilter(false);
        const length = open ? visible.length : options.length;
        if (length) setActive((previous) => event.key === 'ArrowDown' ? (previous + 1) % length : (previous <= 0 ? length - 1 : previous - 1));
      } else if (event.key === 'Enter' && expanded && active >= 0 && active < visible.length) { event.preventDefault(); select(visible[active]); }
    }}/>{loading ? <LoaderCircle className="combo-spinner spin" size={15} aria-label="Loading suggestions"/> : <button type="button" className="combo-toggle" aria-label="Show suggestions" tabIndex={-1} onMouseDown={(event) => event.preventDefault()} onClick={() => { const focused = document.activeElement === input.current; input.current?.focus(); setFilter(false); setOpen((wasOpen) => focused ? !wasOpen : true); }}><ChevronDown size={15}/></button>}</div>
    {expanded && <ul className="combo-list" role="listbox" id={listId}>{visible.map((option, index) => <li id={`${listId}-${index}`} key={`${option.value}-${index}`} role="option" aria-selected={index === active} className={index === active ? 'combo-option active' : 'combo-option'} onMouseDown={(event) => event.preventDefault()} onMouseMove={() => setActive(index)} onClick={() => select(option)}>{option.content ?? option.label}</li>)}</ul>}
  </div>;
}
