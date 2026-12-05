const apiBaseUrl = import.meta.env.VITE_API_BASE_URL ?? '/api/v1';

export async function requestJSON(path, options = {}) {
  const response = await fetch(`${apiBaseUrl}${path}`, {
    ...options,
    credentials: 'include',
    headers: {
      Accept: 'application/json',
      ...options.headers,
    },
  });

  if (response.status === 204) {
    return null;
  }

  const body = await response.json();
  if (!response.ok) {
    throw new Error(body?.error?.message ?? `Solicitud fallida (${response.status})`);
  }

  return body;
}
