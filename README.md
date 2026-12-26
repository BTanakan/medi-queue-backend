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

**ระวัง** คำสั่ง `go run ./cmd/migrate down` ย้อนกลับหนึ่งเวอร์ชัน จากเวอร์ชัน 2 จะลบทั้ง 9 ตารางที่เพิ่มพร้อมข้อมูล และเปลี่ยน `users.role_id` กลับเป็น UUID จากเวอร์ชัน 1 จะลบตาราง `public.users` ด้วย สำรองข้อมูลก่อนย้อนเวอร์ชัน

ก่อนเปลี่ยนระหว่างเวอร์ชัน 1 และ 2 ทั้งสองทิศทาง ให้ตรวจว่า `SELECT count(*) FROM public.users WHERE role_id IS NOT NULL` ได้ 0 หากมีการกำหนดบทบาทอยู่ ให้เตรียมแผนย้ายสิทธิ์ก่อน เพราะ migration จะหยุดและอาจทิ้งสถานะ dirty เพื่อป้องกันการสูญเสียสิทธิ์เดิม

### ผู้ใช้และบทบาทของแต่ละคลินิก

`users.id` และทุกคอลัมน์ `user_id` ที่อ้างอิงผู้ใช้เป็น UUID ตารางอื่นใช้ integer identity เป็นคีย์หลัก บทบาทเริ่มต้นใน `roles` แบ่งตามขอบเขตดังนี้

| ID | บทบาท | หน้าที่ | คอลัมน์ที่ใช้กำหนดสิทธิ์ |
|---|---|---|---|
| 1 | Super Admin | ดูแลแพลตฟอร์ม SaaS | `users.role_id` |
| 2 | Clinic Admin | เจ้าของหรือผู้ดูแลคลินิก | `tenant_members.role_id` |
| 3 | Staff / Receptionist | เจ้าหน้าที่รับนัดหมาย | `tenant_members.role_id` |
| 4 | Doctor / Dentist | แพทย์หรือทันตแพทย์ | `tenant_members.role_id` |
| 5 | Patient | ผู้ป่วย | `tenant_members.role_id` |

- `users.role_id` เป็นจำนวนเต็มที่อ้างถึง Super Admin หรือเป็น `NULL` เมื่อไม่มีสิทธิ์ระดับแพลตฟอร์ม การล็อกอินไม่สร้างสมาชิกคลินิกให้อัตโนมัติ
- `tenant_members` อนุญาตหนึ่งบทบาทต่อคู่คลินิกและผู้ใช้ ผู้ใช้คนเดียวอยู่ได้หลายคลินิก แต่ `doctors.user_id` ไม่ซ้ำทั้งตาราง จึงสร้างโปรไฟล์แพทย์ได้เพียงคลินิกเดียวต่อบัญชี
- `user_details` เก็บข้อมูลเพิ่มเติมได้หนึ่งรายการต่อผู้ใช้ ชื่อจาก Auth0 ยังอยู่ใน `users` และไม่ได้คัดลอกไป `user_details` อัตโนมัติ
- `patients` ใช้ HN ที่ไม่ซ้ำภายในคลินิก ผู้ป่วยยังไม่มีบัญชีได้ แต่ `appointments.user_id` ต้องอ้างถึงบัญชีผู้ใช้ และแพทย์ต้องอยู่ในคลินิกเดียวกับนัด
- `doctor_schedules` เก็บเวลาทำการแบบ `TIME` ส่วน `doctor_holidays` และ `appointments` ใช้ `TIMESTAMPTZ`
- เปิด RLS และถอนสิทธิ์ของ `anon` กับ `authenticated` ในตารางเหล่านี้ API ที่ใช้บัญชีฐานข้อมูลซึ่งข้าม RLS ได้ ต้องตรวจบทบาทและกรองคลินิกตามผู้ใช้ที่ล็อกอินทุกครั้ง

ทดสอบการย้าย schema ขึ้นและลงใน transaction ที่ rollback อัตโนมัติด้วย PowerShell

```powershell
$env:TEST_POSTGRES = '1'
go test -count=1 ./cmd/migrate
```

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
