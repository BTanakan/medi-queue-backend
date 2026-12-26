# Medi Queue Backend

Backend API สำหรับโปรเจกต์ Medi Queue พัฒนาด้วย Go และ Gin ปัจจุบันมี health-check endpoint สำหรับตรวจสอบว่าเซิร์ฟเวอร์ทำงานอยู่

## ความต้องการของระบบ

- Go 1.26.5 หรือใหม่กว่า

## เริ่มต้นใช้งาน

โคลนโปรเจกต์และเข้าไปยังโฟลเดอร์:

```bash
git clone <repository-url>
cd medi-queue-backend
```

### เชื่อมต่อ PostgreSQL บน Supabase

1. คัดลอก `.env.local.example` เป็น `.env.local` ที่โฟลเดอร์หลักของโปรเจกต์
2. ใน [Supabase Dashboard](https://supabase.com/dashboard) เปิดโปรเจกต์ เลือก **Connect** แล้วคัดลอก URI ของ **Session pooler** พอร์ต `5432` มาใส่ใน `DATABASE_URL`
3. แทนที่ตัวแปรรหัสผ่านด้วยรหัสผ่านฐานข้อมูลที่ผ่านการเข้ารหัสแบบ URL และใส่ `?sslmode=require` ท้าย URI หากมีพารามิเตอร์อื่นอยู่แล้วให้ใช้ `&sslmode=require`

Git ติดตามไฟล์ `.env` อยู่ ห้ามใส่รหัสผ่านในไฟล์นั้น ใช้ `.env.local` หรือกำหนด `DATABASE_URL` ผ่าน environment ของเซิร์ฟเวอร์โดยตรง

เมื่อกำหนด URL แล้ว API จะตรวจการเชื่อมต่อก่อนเปิดพอร์ต หากสำเร็จจะแสดง `PostgreSQL connected` หากเชื่อมต่อไม่ได้ API จะหยุดทำงาน หากไม่ได้กำหนด URL ยังใช้ API เดิมได้โดยไม่มีฐานข้อมูล

### รัน API

```bash
go mod download
go run ./cmd/api
```

เซิร์ฟเวอร์จะทำงานที่ `http://localhost:8080`

## API

### Health check

```http
GET /healthz
```

ตัวอย่างเรียกใช้งาน:

```bash
curl http://localhost:8080/healthz
```

ผลลัพธ์เมื่อเซิร์ฟเวอร์ทำงานปกติ:

```json
{
  "status": "ok"
}
```

## ทดสอบและ build

รันทดสอบทั้งหมด:

```bash
go test ./...
```

Build โปรแกรม:

```bash
go build -o medi-queue-backend.exe ./cmd/api
```

## โครงสร้างโปรเจกต์

```text
.
├── cmd/
│   └── api/
│       └── main.go   # จุดเริ่มต้นของ API server
├── api-tests.http    # ตัวอย่าง health-check request
├── go.mod
└── go.sum
```

## หมายเหตุ

- เซิร์ฟเวอร์ใช้พอร์ต `8080`
- `gin.Default()` เปิดใช้งาน Gin Logger และ Recovery middleware
- ค่าจาก environment มีลำดับความสำคัญสูงสุด ตามด้วย `.env.local` และ `.env`
