import PlatformUsers from './pages/PlatformUsers';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { SessionProvider, useSession } from './session';
import { StepUpProvider } from './stepup';
import Layout from './components/Layout';
import SignIn from './pages/SignIn';
import Tenants from './pages/Tenants';
import TenantDetail from './pages/TenantDetail';
import Plans from './pages/Plans';
import Billing from './pages/Billing';
import Audit from './pages/Audit';
import Partners from './pages/Partners';
import PartnerDetail from './pages/PartnerDetail';
import EmailSettings from './pages/EmailSettings';
import { TENANT_TABS } from './pages/tenantTabs';
import ErrorBoundary from './components/ErrorBoundary';
import Toaster from '../../shared/toast/Toaster';

function Routed() {
  const { loading, user } = useSession();
  if (loading) return <p className="empty">Loading…</p>;
  if (!user) return <SignIn />;
  return (
    <Layout>
      <Routes>
        <Route path="/tenants" element={<Tenants />} />
        <Route path="/tenants/:id" element={<TenantDetail extraTabs={TENANT_TABS} />} />
        <Route path="/plans" element={<Plans />} />
        <Route path="/billing" element={<Billing />} />
        <Route path="/partners" element={<Partners />} />
        <Route path="/partners/:id" element={<PartnerDetail />} />
        <Route path="/audit" element={<Audit />} />
        <Route path="/platform-users" element={<PlatformUsers />} />
        <Route path="/email-settings" element={<EmailSettings />} />
        <Route path="*" element={<Navigate to="/tenants" replace />} />
      </Routes>
    </Layout>
  );
}

export default function App() {
  return (
    <BrowserRouter>
      <ErrorBoundary>
      <SessionProvider>
        <StepUpProvider>
          <Routed />
          <Toaster />
        </StepUpProvider>
      </SessionProvider>
      </ErrorBoundary>
    </BrowserRouter>
  );
}
