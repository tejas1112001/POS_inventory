import React from 'react';
import { Navigate, useLocation } from 'react-router-dom';
import { usePos } from '../hooks/usePos';
import { usePermission } from '../context/PermissionContext';
import { NoAccess } from './errors/ErrorScreens';
import PayFirst from '../pages/PayFirst';

export default function ProtectedRoute({ children, module, action = 'view' }) {
  const { currentUser, tenant, impersonation, loading } = usePos();
  const { hasPermission } = usePermission();
  const location = useLocation();

  if (loading) {
    return (
      <div className="flex items-center justify-center py-20 text-muted-foreground">
        Loading session...
      </div>
    );
  }

  if (!currentUser) {
    // Redirect to the sign-in, preserving the intended destination
    return <Navigate to="/login" state={{ from: location }} replace />;
  }

  // A shop that has never paid shows only the payment page. The server also
  // keeps it read-only. Platform support can still look around.
  if (tenant?.awaitingPayment && !impersonation) return <PayFirst />;

  if (module && !hasPermission(module, action)) return <NoAccess />;

  return children;
}
