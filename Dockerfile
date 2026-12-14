FROM python:3.12-slim

WORKDIR /app

COPY requirements.txt .
RUN pip install --no-cache-dir -r requirements.txt

COPY api.py .
COPY app ./app

RUN useradd --create-home --uid 1000 appuser \
    && chown -R appuser /app
USER appuser

EXPOSE 5000

# Один процесс: список активных id хранится в памяти.
CMD ["gunicorn", "--bind", "0.0.0.0:5000", "--workers", "1", "api:app"]
