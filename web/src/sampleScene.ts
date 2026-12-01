import { convertToExcalidrawElements } from '@excalidraw/excalidraw';

// A compact vertical layout stays legible on both phone and desktop canvases.
export function sampleScene() {
  const elements = convertToExcalidrawElements([
    { type: 'text', x: 30, y: -10, text: 'Double-click or double-tap\na box to make it yours', fontSize: 16, fontFamily: 2, strokeColor: '#514d69' },
    { type: 'rectangle', x: 30, y: 42, width: 210, height: 62, backgroundColor: '#e3e2fe', fillStyle: 'solid', strokeColor: '#4a47b1', label: { text: 'An idea', fontSize: 20, fontFamily: 2 } },
    { type: 'arrow', x: 135, y: 109, points: [[0, 0], [0, 30]], strokeColor: '#6965db' },
    { type: 'rectangle', x: 30, y: 144, width: 210, height: 62, backgroundColor: '#fff2ce', fillStyle: 'solid', strokeColor: '#8c5a12', label: { text: 'Make a plan', fontSize: 20, fontFamily: 2 } },
    { type: 'arrow', x: 135, y: 211, points: [[0, 0], [0, 30]], strokeColor: '#6965db' },
    { type: 'rectangle', x: 30, y: 246, width: 210, height: 62, backgroundColor: '#d9f2e6', fillStyle: 'solid', strokeColor: '#26734f', label: { text: 'Bring it to life', fontSize: 20, fontFamily: 2 } },
    { type: 'text', x: 30, y: 326, text: 'Ready? Use Save to… for\nGitHub or Drive.', fontSize: 14, fontFamily: 2, strokeColor: '#514d69' },
  ]);
  return JSON.stringify({ type: 'excalidraw', version: 2, source: 'drawchi', elements, appState: { viewBackgroundColor: '#ffffff' }, files: {}, scrollToContent: true });
}
