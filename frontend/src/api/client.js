const apiBaseUrl = import.meta.env.VITE_API_BASE_URL ?? '/api/v1';

export class ApiError extends Error {
  constructor(message, { status, code, data } = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.data = data;
  }
}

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
    const error = new ApiError(body?.error?.message ?? `Solicitud fallida (${response.status})`, {
      status: response.status,
      code: body?.error?.code,
      data: body?.error?.data,
    });
    if (response.status === 401) window.dispatchEvent(new Event('admin:unauthorized'));
    throw error;
  }

  return body;
}
