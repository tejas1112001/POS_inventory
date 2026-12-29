import ImagePicker from './ImagePicker';
import { preparePhoto } from '@/lib/imageShrink';
import { toast } from '../../../shared/toast/store';
import React, { useEffect, useState } from 'react';

const normalizeOptions = (options = []) => {
  return options.map((option) => {
    if (typeof option === 'string') {
      return { label: option, value: option };
    }
    return option;
  });
};

export default function EntityForm({
  successMessage = 'Changes saved.',
  initialValues = {},
  fields = [],
  onSubmit,
  onCancel,
  onSuccess,
  submitLabel = 'Save',
  autoClose = true,
}) {
  const [formData, setFormData] = useState({ ...initialValues });
  const [error, setError] = useState(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  useEffect(() => {
    setFormData({ ...initialValues });
  }, [initialValues]);

  const handleChange = (name, value) => {
    setFormData((prev) => ({ ...prev, [name]: value }));
  };

  // Picture problems by field: a failed check here or the server's message.
  const [fileErrors, setFileErrors] = useState({});
  // The picture field being made ready; saving waits for it.
  const [preparing, setPreparing] = useState('');
  const handleFileChange = async (name, file) => {
    if (!file) return; // the file window was closed: keep the picture
    setPreparing(name);
    const { dataUrl, problem = '' } = await preparePhoto(file);
    setPreparing('');
    setFileErrors((prev) => ({ ...prev, [name]: problem }));
    if (dataUrl) handleChange(name, dataUrl);
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    if (preparing) return;
    setError(null);
    setIsSubmitting(true);
    try {
      const result = await onSubmit(formData);
      toast.success(successMessage);
      if (typeof onSuccess === 'function') {
        onSuccess(result);
      }
      if (autoClose && typeof onCancel === 'function') {
        onCancel();
      }
    } catch (err) {
      // The user said no to a question onSubmit asked (Remove variants?).
      if (err?.cancelled) return;
      const fieldErr = err?.fields || {};
      const pictures = Object.fromEntries(fields.filter((f) => f.type === 'image' && fieldErr[f.name]).map((f) => [f.name, fieldErr[f.name]]));
      if (Object.keys(pictures).length) setFileErrors((prev) => ({ ...prev, ...pictures }));
      setError(err.message || 'Something went wrong. Please try again.');
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <form onSubmit={handleSubmit}>
      <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
        {fields.map((field) => {
          const value = formData[field.name] ?? '';
          const isRequired = Boolean(field.required);
          const label = field.label || field.name;

          if (field.type === 'textarea') {
            return (
              <div key={field.name} className={field.fullWidth ? 'md:col-span-2' : ''}>
                <label htmlFor={`ef-${field.name}`} className="block text-sm font-medium text-gray-700 mb-1">
                  {label} {isRequired && <span className="text-red-500">*</span>}
                </label>
                <textarea
                  id={`ef-${field.name}`}
                  name={field.name}
                  rows={field.rows || 3}
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  placeholder={field.placeholder}
                  value={value}
                  onChange={(e) => handleChange(field.name, e.target.value)}
                  required={isRequired}
                />
              </div>
            );
          }

          if (field.type === 'select') {
            // field.options may be a function of the values (a category's sub-categories).
            const options = normalizeOptions(typeof field.options === 'function' ? field.options(formData) : field.options);
            return (
              <div key={field.name}>
                <label htmlFor={`ef-${field.name}`} className="block text-sm font-medium text-gray-700 mb-1">
                  {label} {isRequired && <span className="text-red-500">*</span>}
                </label>
                <select
                  id={`ef-${field.name}`}
                  name={field.name}
                  className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500"
                  value={value}
                  onChange={(e) => {
                    handleChange(field.name, e.target.value);
                    // field.alsoSet(value) returns other fields to change with it.
                    if (typeof field.alsoSet === 'function') {
                      const more = field.alsoSet(e.target.value) || {};
                      setFormData((prev) => ({ ...prev, ...more }));
                    }
                  }}
                  required={isRequired}
                >
                  {options.map((option) => (
                    <option key={option.value} value={option.value}>
                      {option.label}
                    </option>
                  ))}
                </select>
              </div>
            );
          }

          // A custom field draws itself: render({ value, onChange, values,
          // setBusy }). Saving waits while it is busy.
          if (field.type === 'custom') {
            return (
              <div key={field.name} className={field.fullWidth ? 'md:col-span-2' : ''}>
                {!field.ownLabel && <span className="block text-sm font-medium text-gray-700 mb-1">{label}</span>}
                {field.render({ value: formData[field.name], onChange: (v) => handleChange(field.name, v), values: formData, setBusy: (b) => setPreparing(b ? field.name : '') })}
              </div>
            );
          }

          if (field.type === 'image') {
            return (
              <div key={field.name} className={field.fullWidth ? 'md:col-span-2' : ''}>
                <ImagePicker
                  id={`ef-${field.name}`}
                  label={label}
                  value={value}
                  saved={initialValues[field.name] || ''}
                  error={fileErrors[field.name]}
                  busy={preparing === field.name}
                  onFile={(file) => handleFileChange(field.name, file)}
                  onRemove={() => {
                    setFileErrors((prev) => ({ ...prev, [field.name]: '' }));
                    handleChange(field.name, '');
                  }}
                />
              </div>
            );
          }

          // field.warn(formData) returns a warning shown under the input
          // (saving is still allowed).
          const warning = typeof field.warn === 'function' ? field.warn(formData) : '';
          // field.disabled may be a function of the values; field.attrs are
          // extra input attributes (inputMode, maxLength, pattern, min, max…).
          const disabled = typeof field.disabled === 'function' ? field.disabled(formData) : Boolean(field.disabled);
          const describedBy = [field.hint && `ef-${field.name}-hint`, warning && `ef-${field.name}-warn`].filter(Boolean).join(' ') || undefined;
          return (
            <div key={field.name}>
              <label htmlFor={`ef-${field.name}`} className="block text-sm font-medium text-gray-700 mb-1">
                {label} {isRequired && <span className="text-red-500">*</span>}
              </label>
              <input
                id={`ef-${field.name}`}
                name={field.name}
                type={field.type || 'text'}
                step={field.type === 'number' ? field.step || 'any' : undefined}
                className="w-full px-3 py-2 border border-gray-600 rounded-lg focus:ring-blue-500 focus:border-blue-500 disabled:bg-gray-100 disabled:text-gray-500"
                placeholder={typeof field.placeholder === 'function' ? field.placeholder(formData) : field.placeholder}
                value={value}
                onChange={(e) => handleChange(field.name, e.target.value)}
                required={isRequired}
                disabled={disabled}
                aria-describedby={describedBy}
                {...(field.attrs || {})}
              />
              {field.hint && (
                <p id={`ef-${field.name}-hint`} className="mt-1 text-xs text-gray-500">
                  {field.hint}
                </p>
              )}
              {warning && (
                <p id={`ef-${field.name}-warn`} className="mt-1 text-xs text-amber-700">
                  {warning}
                </p>
              )}
            </div>
          );
        })}
      </div>

      {error && (
        <div className="mt-4 text-sm text-red-600">
          {error}
        </div>
      )}

      <div className="mt-6 flex justify-end space-x-2">
        <button
          type="button"
          className="inline-flex justify-center rounded-md border border-transparent bg-gray-100 px-4 py-2 text-sm font-medium text-gray-700 hover:bg-gray-200 focus:outline-none focus-visible:ring-2 focus-visible:ring-gray-500 focus-visible:ring-offset-2"
          onClick={onCancel}
          disabled={isSubmitting}
        >
          Cancel
        </button>
        <button
          type="submit"
          className="inline-flex justify-center rounded-lg border border-transparent bg-primary bg-primary-gradient px-4 py-2 text-sm font-semibold text-primary-foreground hover:brightness-95 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 disabled:opacity-60"
          disabled={isSubmitting || Boolean(preparing)}
        >
          {isSubmitting ? 'Saving...' : submitLabel}
        </button>
      </div>
    </form>
  );
}
