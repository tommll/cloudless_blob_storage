import { Routes, Route, Link, useNavigate } from 'react-router-dom';
import MigrationList from './components/MigrationList';
import MigrationForm from './components/MigrationForm';
import MigrationDetails from './components/MigrationDetails';

function App() {
  const navigate = useNavigate();

  return (
    <div>
      <div className="header">
        <div className="container">
          <h1>Migration Manager</h1>
          <p style={{ marginTop: '8px', color: '#666' }}>
            Zero-downtime cloud migrations for Cloudless Blob
          </p>
        </div>
      </div>

      <div className="container">
        <Routes>
          <Route path="/" element={<MigrationList />} />
          <Route path="/new" element={<MigrationForm />} />
          <Route path="/migration/:name" element={<MigrationDetails />} />
        </Routes>
      </div>
    </div>
  );
}

export default App;
