import { lazy } from 'react';
import { Route, Routes } from 'react-router-dom';
import { Layout } from '@/components/layout/Layout';
import Home from '@/pages/Home';

// Home ships in the main bundle; the other pages load on first visit.
const Features = lazy(() => import('@/pages/Features'));
const Industries = lazy(() => import('@/pages/Industries'));
const Pricing = lazy(() => import('@/pages/Pricing'));
const Contact = lazy(() => import('@/pages/Contact'));
const Terms = lazy(() => import('@/pages/Terms'));
const Privacy = lazy(() => import('@/pages/Privacy'));
const NotFound = lazy(() => import('@/pages/NotFound'));
const Partners = lazy(() => import('@/pages/Partners'));
const PartnerApply = lazy(() => import('@/pages/PartnerApply'));
const PartnerLogin = lazy(() => import('@/pages/PartnerLogin'));
const PartnerForgot = lazy(() => import('@/pages/PartnerForgot'));
const PartnerSetPassword = lazy(() => import('@/pages/PartnerSetPassword'));
const PartnerDashboard = lazy(() => import('@/pages/PartnerDashboard'));

export default function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<Home />} />
        <Route path="features" element={<Features />} />
        <Route path="industries" element={<Industries />} />
        <Route path="pricing" element={<Pricing />} />
        <Route path="contact" element={<Contact />} />
        <Route path="terms" element={<Terms />} />
        <Route path="privacy" element={<Privacy />} />
        <Route path="partners" element={<Partners />} />
        <Route path="partners/apply" element={<PartnerApply />} />
        <Route path="partners/login" element={<PartnerLogin />} />
        <Route path="partners/forgot" element={<PartnerForgot />} />
        <Route path="partners/set-password" element={<PartnerSetPassword />} />
        <Route path="partners/dashboard" element={<PartnerDashboard />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  );
}
