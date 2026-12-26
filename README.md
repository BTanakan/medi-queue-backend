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

### Database migrations

รันจากโฟลเดอร์หลักโดยใช้ `DATABASE_URL` ของ Supabase Session pooler หรือ Direct connection

```bash
go run ./cmd/migrate up
go run ./cmd/migrate version
```

คำสั่ง `up` ใช้ไฟล์ใน `migrations/` และเก็บเวอร์ชันใน `medi_migrations.schema_migrations` แยกจากการเปิด API

**ระวัง** คำสั่ง `go run ./cmd/migrate down` ย้อนกลับหนึ่งเวอร์ชัน หากอยู่ที่เวอร์ชัน 1 จะลบตาราง `public.users` พร้อมข้อมูลทั้งหมด

ตาราง `public.users` ใช้ `auth0_sub` เป็นค่าที่ไม่ซ้ำกัน เปิด RLS และจำกัดการเข้าถึงจาก `anon` และ `authenticated` ให้ backend ใช้สิทธิ์ฐานข้อมูลที่เข้าถึงตารางได้ ส่วน `role_id` เป็น UUID ที่เว้นว่างได้และยังไม่มี foreign key

### รัน API

```bash
go mod download
go run ./cmd/api
```

เซิร์ฟเวอร์จะทำงานที่ `http://localhost:8080`

## API

### ผู้ใช้ที่ล็อกอินผ่าน Auth0

ให้ frontend ขอ access token สำหรับ `AUTH0_AUDIENCE` พร้อม scope `openid profile email` แล้วเรียก `GET /api/v1/me` หลังล็อกอิน โดยส่ง `Authorization: Bearer <access_token>`

ครั้งแรกที่พบ `sub` ใหม่ ระบบอ่าน `/userinfo` จาก Auth0 ตรวจว่า `sub` ตรงกัน แล้วสร้างผู้ใช้จาก `email`, `given_name` และ `family_name` ค่าที่ไม่มีและ `role_id` จะเป็น `null` ครั้งถัดไประบบอ่านข้อมูลจาก PostgreSQL โดยไม่เขียนทับโปรไฟล์เดิม ผลลัพธ์มี `authenticated`, `sub` และ `user`

หากไม่มี token หรือ token ไม่ถูกต้อง ระบบตอบ 401 หาก Auth0 ปฏิเสธการอ่านโปรไฟล์จะตอบ 403 หากตรวจโปรไฟล์ไม่ได้จะตอบ 502 และหากฐานข้อมูลไม่พร้อมจะตอบ 503

ทดสอบด้วย `api-tests.http` โดยตั้ง `AUTH0_ACCESS_TOKEN` ใน environment ของ HTTP client อย่าบันทึก token ลง Git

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
