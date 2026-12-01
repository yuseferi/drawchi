import { useEffect, useRef, useState } from 'react';
import { ArrowRight, Plus } from 'lucide-react';
import { CaptureUpdateAction, convertToExcalidrawElements, mutateElement, newElementWith, sceneCoordsToViewportCoords, viewportCoordsToSceneCoords } from '@excalidraw/excalidraw';
import type { ExcalidrawArrowElement, ExcalidrawElement, ExcalidrawLinearElement, PointBinding } from '@excalidraw/excalidraw/element/types';
import type { AppState, ExcalidrawImperativeAPI } from '@excalidraw/excalidraw/types';

type Shape = Extract<ExcalidrawElement, { type: 'rectangle' | 'diamond' | 'ellipse' }>;
type Side = 'top' | 'right' | 'bottom' | 'left';
type Hover = { id: string; side: Side; x: number; y: number };
const normals: Record<Side, [number, number]> = { top: [0, -1], right: [1, 0], bottom: [0, 1], left: [-1, 0] };

function available(state: AppState) {
  // 0.18.1 uses selectedElementsAreBeingDragged, not draggingElement, and
  // editingTextElement / editingLinearElement rather than editingElement.
  return state.activeTool.type === 'selection' && !state.editingTextElement &&
    !state.editingLinearElement && !state.newElement && !state.multiElement &&
    !state.resizingElement && !state.selectionElement && !state.isResizing &&
    !state.isRotating && !state.selectedElementsAreBeingDragged &&
    state.cursorButton !== 'down' && !state.viewModeEnabled;
}

function midpoint(shape: Shape, side: Side) {
  const [nx, ny] = normals[side];
  return { x: shape.x + shape.width / 2 + nx * shape.width / 2, y: shape.y + shape.height / 2 + ny * shape.height / 2 };
}

function segmentDistance(x: number, y: number, ax: number, ay: number, bx: number, by: number) {
  const dx = bx - ax, dy = by - ay;
  const t = Math.max(0, Math.min(1, ((x - ax) * dx + (y - ay) * dy) / (dx * dx + dy * dy || 1)));
  return Math.hypot(x - ax - t * dx, y - ay - t * dy);
}

// Use the actual outline, not the bounding box, for diamonds and ellipses.
function borderDistance(shape: Shape, x: number, y: number) {
  const cx = shape.x + shape.width / 2, cy = shape.y + shape.height / 2;
  const rx = shape.width / 2, ry = shape.height / 2;
  let points: [number, number][];
  if (shape.type === 'rectangle') points = [[cx - rx, cy - ry], [cx + rx, cy - ry], [cx + rx, cy + ry], [cx - rx, cy + ry]];
  else if (shape.type === 'diamond') points = [[cx, cy - ry], [cx + rx, cy], [cx, cy + ry], [cx - rx, cy]];
  else points = Array.from({ length: 48 }, (_, i) => [cx + rx * Math.cos(i * Math.PI / 24), cy + ry * Math.sin(i * Math.PI / 24)]);
  return Math.min(...points.map(([ax, ay], i) => segmentDistance(x, y, ax, ay, ...points[(i + 1) % points.length])));
}

function nearestSide(shape: Shape, x: number, y: number): Side {
  const sides: Side[] = ['top', 'right', 'bottom', 'left'];
  return sides.reduce((best, side) => {
    const a = midpoint(shape, best), b = midpoint(shape, side);
    return Math.hypot(x - b.x, y - b.y) < Math.hypot(x - a.x, y - a.y) ? side : best;
  });
}

function isEligibleShape(element: ExcalidrawElement): element is Shape {
  return (element.type === 'rectangle' || element.type === 'diamond' || element.type === 'ellipse') &&
    !element.isDeleted && !element.locked && element.angle === 0 && element.width > 0 && element.height > 0;
}

function selectedShape(state: AppState, elements: readonly ExcalidrawElement[]) {
  const ids = Object.keys(state.selectedElementIds).filter(id => state.selectedElementIds[id]);
  if (ids.length !== 1) return null;
  const element = elements.find(item => item.id === ids[0]);
  return element && isEligibleShape(element) ? element : null;
}

export function buildQuickAdd(source: Shape, side: Side, connected: boolean) {
  const [nx, ny] = normals[side];
  const edge = midpoint(source, side);
  // Excalidraw uses a minimum gap of one scene unit for normal arrow bindings.
  const start = { x: edge.x + nx, y: edge.y + ny };
  const targetCenter = { x: edge.x + nx * 140, y: edge.y + ny * 120 };
  const end = connected ? { x: edge.x + nx * 79, y: edge.y + ny * 79 } : { x: edge.x + nx * 100, y: edge.y + ny * 100 };
  const target = connected ? convertToExcalidrawElements([{ type: 'rectangle', x: targetCenter.x - 60, y: targetCenter.y - 40, width: 120, height: 80, strokeColor: source.strokeColor, backgroundColor: source.backgroundColor, fillStyle: source.fillStyle, strokeWidth: source.strokeWidth, strokeStyle: source.strokeStyle, roughness: source.roughness, opacity: source.opacity, roundness: source.roundness }])[0] : null;
  const points = [[0, 0], [end.x - start.x, end.y - start.y]] as unknown as ExcalidrawLinearElement['points'];
  const generated = convertToExcalidrawElements([{ type: 'arrow', x: start.x, y: start.y, points, strokeColor: source.strokeColor, strokeWidth: source.strokeWidth, roughness: source.roughness }])[0];
  if (generated.type !== 'arrow') throw new Error('Expected an arrow');
  // The converter nudges linear endpoints by half a unit, even without
  // bindings. Restore exact endpoints so the stored binding gap matches them.
  const arrow = newElementWith(generated, { points, startBinding: { elementId: source.id, focus: 0, gap: 1 }, endBinding: target ? { elementId: target.id, focus: 0, gap: 1 } : null });
  const updatedSource = newElementWith(source, { boundElements: [...(source.boundElements || []), { type: 'arrow', id: arrow.id }] });
  const updatedTarget = target && newElementWith(target, { boundElements: [{ type: 'arrow', id: arrow.id }] });
  return { source: updatedSource, target: updatedTarget, arrow };
}

// `focus` is a fraction of the edge's half-length (-1..1, 0 = the midpoint), so a
// fixed focus threshold would miss real drops on tall shapes and over-snap tiny
// ones. Compare in scene units instead, capped to the middle of each edge.
// Excalidraw does not reposition an endpoint when updateScene replaces an arrow,
// so move it explicitly as well as changing focus.
export function centreNewArrow(arrow: ExcalidrawArrowElement, elements: readonly ExcalidrawElement[], snapDistance = 16) {
  if (arrow.points.length < 2 || arrow.isDeleted) return null;
  const xs = arrow.points.map(p => p[0]), ys = arrow.points.map(p => p[1]);
  const cx = arrow.x + (Math.min(...xs) + Math.max(...xs)) / 2;
  const cy = arrow.y + (Math.min(...ys) + Math.max(...ys)) / 2;
  const cos = Math.cos(arrow.angle), sin = Math.sin(arrow.angle);
  const points = arrow.points.map(([x, y]) => {
    const dx = arrow.x + x - cx, dy = arrow.y + y - cy;
    return [cx + dx * cos - dy * sin, cy + dx * sin + dy * cos];
  });
  let startBinding = arrow.startBinding, endBinding = arrow.endBinding;
  let changed = false;
  const centre = (binding: PointBinding | null, index: number) => {
    if (!binding) return binding;
    const shape = elements.find(element => element.id === binding.elementId);
    if (!shape || shape.isDeleted || (shape.type !== 'rectangle' && shape.type !== 'diamond' && shape.type !== 'ellipse') || shape.width <= 0 || shape.height <= 0) return binding;
    const shapeCx = shape.x + shape.width / 2, shapeCy = shape.y + shape.height / 2;
    const sc = Math.cos(shape.angle), ss = Math.sin(shape.angle);
    const dx = points[index][0] - shapeCx, dy = points[index][1] - shapeCy;
    const localX = shapeCx + dx * sc + dy * ss, localY = shapeCy - dx * ss + dy * sc;
    const side = nearestSide(shape, localX, localY);
    const halfEdge = side === 'left' || side === 'right' ? shape.height / 2 : shape.width / 2;
    const snapLimit = Math.max(0.05, Math.min(0.45, snapDistance / halfEdge));
    if (arrow.elbowed && 'fixedPoint' in binding && Array.isArray(binding.fixedPoint)) {
      // Elbows always have focus 0; their actual attachment is fixedPoint.
      const fixed = binding.fixedPoint as [number, number];
      const along = side === 'left' || side === 'right' ? fixed[1] : fixed[0];
      if (Math.abs(along - 0.5) * 2 * halfEdge > snapDistance) return binding;
      const fixedPoint: [number, number] = side === 'top' ? [0.5, 0] : side === 'bottom' ? [0.5, 1] : side === 'left' ? [0, 0.5] : [1, 0.5];
      if (fixed[0] === fixedPoint[0] && fixed[1] === fixedPoint[1]) return binding;
      changed = true;
      return { ...binding, focus: 0, fixedPoint };
    }
    if (Math.abs(binding.focus) > snapLimit) return binding;
    const edge = midpoint(shape, side), [nx, ny] = normals[side];
    const targetX = edge.x + nx * binding.gap, targetY = edge.y + ny * binding.gap;
    const ex = targetX - shapeCx, ey = targetY - shapeCy;
    const x = shapeCx + ex * sc - ey * ss, y = shapeCy + ex * ss + ey * sc;
    if (binding.focus === 0 && Math.hypot(points[index][0] - x, points[index][1] - y) < 0.01) return binding;
    points[index] = [x, y];
    changed = true;
    return { ...binding, focus: 0 };
  };
  startBinding = centre(startBinding, 0);
  endBinding = centre(endBinding, points.length - 1);
  if (!changed) return null;
  if (arrow.elbowed) return newElementWith(arrow, { startBinding, endBinding });
  const [x, y] = points[0];
  const local = points.map(p => [p[0] - x, p[1] - y]) as unknown as ExcalidrawLinearElement['points'];
  const px = points.map(p => p[0]), py = points.map(p => p[1]);
  return newElementWith(arrow, { x, y, angle: 0 as ExcalidrawArrowElement['angle'], points: local, width: Math.max(...px) - Math.min(...px), height: Math.max(...py) - Math.min(...py), startBinding, endBinding });
}

function useCentreNewArrows(api: ExcalidrawImperativeAPI) {
  const snapped = useRef(new Set<string>());
  useEffect(() => {
    const known = new Set(api.getSceneElementsIncludingDeleted().map(element => element.id));
    const pending = new Set<string>();
    const undone = new Set<string>();
    snapped.current.clear();
    let alive = true;
    const off = api.onChange((elements, state) => {
      const drawing = state.newElement;
      if (drawing?.type === 'arrow' && !known.has(drawing.id) && !snapped.current.has(drawing.id)) pending.add(drawing.id);
      const live = new Set(elements.filter(element => !element.isDeleted).map(element => element.id));
      for (const id of snapped.current) {
        if (!live.has(id)) undone.add(id);
        else if (undone.delete(id)) pending.add(id);
      }
      for (const element of elements) if (element.id !== drawing?.id && !pending.has(element.id)) known.add(element.id);
      if (state.newElement || state.multiElement || state.cursorButton === 'down' || !pending.size) return;
      const ids = [...pending];
      pending.clear();
      for (const id of ids) { known.add(id); snapped.current.add(id); }
      queueMicrotask(() => {
        if (!alive) return;
        const all = api.getSceneElementsIncludingDeleted();
        // 20 screen pixels, so the snap feels the same at every zoom level.
        const snapDistance = 20 / (api.getAppState().zoom?.value || 1);
        const replacements = new Map<string, ExcalidrawArrowElement>();
        for (const id of ids) {
          const arrow = all.find(element => element.id === id);
          if (arrow?.type !== 'arrow' || !('elbowed' in arrow)) continue;
          const result = centreNewArrow(arrow, all, snapDistance);
          if (result) replacements.set(id, result);
        }
        if (!replacements.size) return;
        let next = all.map(element => replacements.get(element.id) || element);
        // Elbow paths depend on fixedPoint and are routed by Excalidraw's
        // mutateElement only after the new element is registered in its scene.
        if ([...replacements.values()].some(arrow => arrow.elbowed)) {
          api.updateScene({ elements: next });
          for (const arrow of replacements.values()) if (arrow.elbowed) mutateElement(arrow, { startBinding: arrow.startBinding, endBinding: arrow.endBinding });
          next = [...api.getSceneElementsIncludingDeleted()];
        }
        // Fold this correction into the just-finished draw rather than making
        // a separate undo step; the scene update still triggers onChange.
        api.updateScene({ elements: next, captureUpdate: CaptureUpdateAction.NEVER });
      });
    });
    return () => { alive = false; off(); };
  }, [api]);
}

export default function CanvasQuickAdd({ api, busy, onInteract }: { api: ExcalidrawImperativeAPI; busy: boolean; onInteract: () => void }) {
  useCentreNewArrows(api);
  const layer = useRef<HTMLDivElement>(null);
  const [hover, setHover] = useState<Hover | null>(null);
  const hoverRef = useRef<Hover | null>(null);
  const lastEdge = useRef<{ id: string; side: Side } | null>(null);
  const pointerHover = useRef<{ id: string; side: Side } | null>(null);
  const addRef = useRef<(connected: boolean, selectedOnly?: boolean) => void>(() => {});
  const setVisible = (next: Hover | null) => {
    const prev = hoverRef.current;
    if (prev?.id === next?.id && prev?.side === next?.side && prev?.x === next?.x && prev?.y === next?.y) return;
    hoverRef.current = next;
    setHover(next);
  };

  useEffect(() => {
    const wrap = layer.current?.parentElement;
    if (!wrap || busy) { setVisible(null); return; }
    const hide = () => setVisible(null);
    const show = (shape: Shape, side: Side, state: AppState) => {
      const edge = midpoint(shape, side);
      const viewport = sceneCoordsToViewportCoords({ sceneX: edge.x, sceneY: edge.y }, state);
      const rect = wrap.getBoundingClientRect();
      setVisible({ id: shape.id, side, x: viewport.x - rect.left, y: viewport.y - rect.top });
    };
    const refresh = (state: AppState = api.getAppState(), elements: readonly ExcalidrawElement[] = api.getSceneElements()) => {
      if (!available(state) || wrap.classList.contains('canvas-busy') || Object.keys(state.selectedElementIds).length > 1) { hide(); return; }
      const hovered = pointerHover.current && elements.find(element => element.id === pointerHover.current?.id);
      if (hovered && isEligibleShape(hovered)) { show(hovered, pointerHover.current!.side, state); return; }
      const selected = selectedShape(state, elements);
      if (selected) show(selected, lastEdge.current?.id === selected.id ? lastEdge.current.side : 'right', state);
      else hide();
    };
    const move = (event: PointerEvent) => {
      if (event.target instanceof Element && event.target.closest('.canvas-quick-add-button')) return;
      const state = api.getAppState();
      if (event.buttons || !available(state) || wrap.classList.contains('canvas-busy') || Object.keys(state.selectedElementIds).length > 1) { pointerHover.current = null; hide(); return; }
      if (!(event.target instanceof HTMLCanvasElement)) { pointerHover.current = null; refresh(state); return; }
      // Keep the controls open while crossing the small gap between buttons.
      const actions = layer.current?.querySelector('.canvas-quick-add-actions')?.getBoundingClientRect();
      if (actions && event.clientX >= actions.left - 4 && event.clientX <= actions.right + 4 && event.clientY >= actions.top - 4 && event.clientY <= actions.bottom + 4) return;
      const point = viewportCoordsToSceneCoords(event, state);
      const elements = api.getSceneElements();
      for (let i = elements.length - 1; i >= 0; i--) {
        const shape = elements[i];
        if (!isEligibleShape(shape)) continue;
        if (borderDistance(shape, point.x, point.y) > 14 / state.zoom.value) continue;
        const side = nearestSide(shape, point.x, point.y);
        pointerHover.current = { id: shape.id, side };
        lastEdge.current = { id: shape.id, side };
        show(shape, side, state);
        return;
      }
      pointerHover.current = null;
      refresh(state, elements);
    };
    const down = (event: PointerEvent) => {
      if (!(event.target instanceof Element && event.target.closest('.canvas-quick-add-button'))) { pointerHover.current = null; hide(); }
    };
    const leave = () => { pointerHover.current = null; refresh(); };
    const blur = () => { pointerHover.current = null; hide(); };
    const focus = () => refresh();
    const key = (event: KeyboardEvent) => {
      if (!event.altKey || event.metaKey || event.ctrlKey || event.shiftKey || event.repeat || (event.code !== 'KeyA' && event.code !== 'KeyN')) return;
      const target = event.target;
      if (target instanceof Element && (target.closest('input, textarea, select, [contenteditable]:not([contenteditable="false"])') || (target instanceof HTMLElement && target.isContentEditable))) return;
      const state = api.getAppState();
      if (!available(state) || state.openDialog || wrap.classList.contains('canvas-busy') || !selectedShape(state, api.getSceneElements())) return;
      event.preventDefault();
      event.stopPropagation();
      addRef.current(event.code === 'KeyN', true);
    };
    const offChange = api.onChange((elements, state) => refresh(state, elements));
    const offScroll = api.onScrollChange(() => { pointerHover.current = null; refresh(); });
    wrap.addEventListener('pointermove', move);
    wrap.addEventListener('pointerleave', leave);
    window.addEventListener('pointerdown', down, true);
    window.addEventListener('blur', blur);
    window.addEventListener('focus', focus);
    window.addEventListener('keydown', key, true);
    refresh();
    return () => {
      offChange(); offScroll();
      wrap.removeEventListener('pointermove', move);
      wrap.removeEventListener('pointerleave', leave);
      window.removeEventListener('pointerdown', down, true);
      window.removeEventListener('blur', blur);
      window.removeEventListener('focus', focus);
      window.removeEventListener('keydown', key, true);
    };
  }, [api, busy]);

  const add = (connected: boolean, selectedOnly = false) => {
    const current = hoverRef.current;
    const state = api.getAppState();
    if (busy || !available(state) || Object.keys(state.selectedElementIds).length > 1) { setVisible(null); return; }
    const elements = api.getSceneElementsIncludingDeleted();
    const source = selectedOnly ? selectedShape(state, elements) : elements.find(element => element.id === current?.id);
    if (!source || !isEligibleShape(source)) { setVisible(null); return; }
    const side = selectedOnly ? (lastEdge.current?.id === source.id ? lastEdge.current.side : 'right') : current?.side || 'right';
    const result = buildQuickAdd(source, side, connected);
    onInteract();
    pointerHover.current = null;
    api.updateScene({ elements: [...elements.map(element => element.id === source.id ? result.source : element), ...(result.target ? [result.target] : []), result.arrow], appState: { selectedElementIds: { [result.target?.id || result.arrow.id]: true } }, captureUpdate: CaptureUpdateAction.IMMEDIATELY });
    setVisible(null);
  };
  addRef.current = add;

  const [nx, ny] = hover ? normals[hover.side] : [0, 0];
  return <div ref={layer} className="canvas-quick-add">
    {hover && !busy && <div className={`canvas-quick-add-actions ${ny ? 'vertical' : 'horizontal'}`} style={{ left: hover.x + nx * 30, top: hover.y + ny * 30 }}>
      <button type="button" className="canvas-quick-add-button" aria-label="Add connected arrow" aria-keyshortcuts="Alt+A" title="Add connected arrow (Alt+A)" onPointerDown={event => event.preventDefault()} onClick={() => add(false)}><ArrowRight size={16} style={{ transform: `rotate(${hover.side === 'top' ? -90 : hover.side === 'bottom' ? 90 : hover.side === 'left' ? 180 : 0}deg)` }}/></button>
      <button type="button" className="canvas-quick-add-button" aria-label="Add connected shape" aria-keyshortcuts="Alt+N" title="Add connected shape (Alt+N)" onPointerDown={event => event.preventDefault()} onClick={() => add(true)}><Plus size={17}/></button>
    </div>}
  </div>;
}
