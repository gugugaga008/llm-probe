import React from 'react';
import ReactDOM from 'react-dom/client';
import './styles/theme.css';
import { AuthGate } from './components/AuthGate';

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <AuthGate />
  </React.StrictMode>
);
