import { useEffect, useState } from 'react';
import ObjectBrowser from './components/ObjectBrowser';
import Migrations from './components/Migrations';
import { checkGateway, getGatewayUrl, setGatewayUrl, type GatewayStatus } from './api';
import { useBuckets } from './buckets';

type Tab = 'objects' | 'migrations';

export default function App() {
  const { buckets, addBucket, removeBucket } = useBuckets();
  const [selected, setSelected] = useState<string | null>(buckets[0] ?? null);
  const [newBucket, setNewBucket] = useState('');
  const [tab, setTab] = useState<Tab>('objects');
  const [status, setStatus] = useState<GatewayStatus | null>(null);
  const [gatewayInput, setGatewayInput] = useState(getGatewayUrl());
  const [showSettings, setShowSettings] = useState(false);

  useEffect(() => {
    let cancelled = false;
    const probe = () => checkGateway().then((s) => !cancelled && setStatus(s));
    probe();
    const timer = setInterval(probe, 10000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [gatewayInput]);

  const add = (event: React.FormEvent) => {
    event.preventDefault();
    const name = newBucket.trim();
    if (!name) return;
    addBucket(name);
    setSelected(name);
    setNewBucket('');
  };

  const drop = (name: string) => {
    removeBucket(name);
    if (selected === name) setSelected(null);
  };

  const saveGateway = (event: React.FormEvent) => {
    event.preventDefault();
    setGatewayUrl(gatewayInput);
    setGatewayInput(getGatewayUrl());
    setShowSettings(false);
  };

  return (
    <div className="app">
      <header className="header">
        <div>
          <h1>Cloudless Blob Console</h1>
          <p className="subtitle">Logical buckets across AWS, Azure and GCP</p>
        </div>
        <div className="header-right">
          <span className={`status ${status?.reachable ? 'status-ok' : 'status-bad'}`}>
            {status ? (status.reachable ? 'gateway online' : 'gateway unreachable') : 'checking…'}
          </span>
          <button className="link" onClick={() => setShowSettings(!showSettings)}>
            {getGatewayUrl()}
          </button>
        </div>
      </header>

      {showSettings && (
        <form className="settings" onSubmit={saveGateway}>
          <label>
            Gateway URL
            <input
              className="input"
              value={gatewayInput}
              onChange={(e) => setGatewayInput(e.target.value)}
              placeholder="/gw"
            />
          </label>
          <button className="button button-primary" type="submit">
            Save
          </button>
          <p className="hint">
            Leave as <code>/gw</code> to use the dev-server proxy. An absolute URL talks to the
            gateway directly and requires it to send CORS headers on the S3 routes.
            {status && <> Last probe: {status.detail}.</>}
          </p>
        </form>
      )}

      <nav className="tabs">
        <button className={tab === 'objects' ? 'tab tab-active' : 'tab'} onClick={() => setTab('objects')}>
          Objects
        </button>
        <button
          className={tab === 'migrations' ? 'tab tab-active' : 'tab'}
          onClick={() => setTab('migrations')}
        >
          Migrations
        </button>
      </nav>

      <main className="layout">
        {tab === 'objects' && (
          <aside className="sidebar">
            <h3>Buckets</h3>
            <form onSubmit={add} className="sidebar-form">
              <input
                className="input"
                placeholder="logical bucket name"
                value={newBucket}
                onChange={(e) => setNewBucket(e.target.value)}
              />
              <button className="button button-primary" type="submit">
                Add
              </button>
            </form>
            <ul className="bucket-list">
              {buckets.map((bucket) => (
                <li key={bucket} className={bucket === selected ? 'bucket bucket-active' : 'bucket'}>
                  <button className="bucket-name" onClick={() => setSelected(bucket)}>
                    {bucket}
                  </button>
                  <button className="link link-danger" onClick={() => drop(bucket)} title="Remove from list">
                    ×
                  </button>
                </li>
              ))}
            </ul>
            <p className="hint">
              The gateway has no ListBuckets endpoint, so this list lives in your browser. Names must
              already exist in the gateway's routing table.
            </p>
          </aside>
        )}

        <section className="content">
          {tab === 'migrations' ? (
            <Migrations />
          ) : selected ? (
            <ObjectBrowser bucket={selected} />
          ) : (
            <div className="card">
              <p className="empty">Add a logical bucket to start browsing objects.</p>
            </div>
          )}
        </section>
      </main>
    </div>
  );
}
