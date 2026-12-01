import { ArrowRight, PenLine } from 'lucide-react';

export default function Welcome({ busy, onStart, onSample }: { busy: boolean; onStart: () => void; onSample: () => void }) {
  return <section className="welcome" aria-labelledby="welcome-title">
    <div className="welcome-inner">
      <div className="welcome-copy">
        <span className="welcome-kicker"><span/> YOUR SPACE TO THINK</span>
        <h1 id="welcome-title">Diagrams you<br/><em>can keep.</em></h1>
        <p>Sketch with Excalidraw. Your drawings save automatically in this browser, no account needed.</p>
        <div className="welcome-actions">
          <button className="button button-dark" onClick={onStart} disabled={busy}><PenLine size={17}/> Start drawing <ArrowRight size={16}/></button>
          <button className="button button-light" onClick={onSample} disabled={busy}>Try a sample</button>
        </div>
        <p className="welcome-note">Want to keep drawings with your work? Save them to GitHub or Google Drive when you’re ready.</p>
      </div>
      <div className="welcome-preview" aria-hidden="true">
        <div className="welcome-preview-top"><span/><span/><span/><small>A LITTLE IDEA, MAPPED OUT</small></div>
        <div className="welcome-preview-body">
          <div className="welcome-node welcome-node-one"><span>01</span> An idea</div>
          <div className="welcome-connector">↓</div>
          <div className="welcome-node welcome-node-two"><span>02</span> Make a plan</div>
          <div className="welcome-connector">↓</div>
          <div className="welcome-node welcome-node-three"><span>03</span> Bring it to life</div>
        </div>
        <div className="welcome-preview-caption">A PLACE FOR WORK IN PROGRESS <span>✳</span></div>
      </div>
    </div>
  </section>;
}
